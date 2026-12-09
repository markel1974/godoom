package vehicle

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

const (
	reverseRatio = 3.45
	finalDrive   = 3.55
)

// Defines per-gear speed thresholds and torque multipliers used for drivetrain calculations.
var (
	_gearTopFractions = []float64{0.22, 0.44, 0.68, 0.86, 1.00}
	_gearTorqueMults  = []float64{1.00, 0.95, 0.90, 0.85, 0.80}
	_gearRatios       = []float64{3.40, 2.15, 1.50, 1.12, 0.88}
)

// RaycastFn casts a ray from a world point along a direction up to a maximum distance.
// It returns the hit distance, surface normal, and whether an intersection occurred.
type RaycastFn func(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist float64) (dist float64, nx, ny, nz float64, hit bool)

// Vehicle simulates a wheeled vehicle using raycast suspension, tire friction, steering, braking, and drive forces.
type Vehicle struct {
	entity *rigid_body.Entity

	raycastFn RaycastFn

	// Drivetrain configuration
	maxEngineTorque float64 // Peak engine torque in N*m
	maxBrakeTorque  float64 // Peak service brake torque in N*m
	maxSpeed        float64 // Maximum forward longitudinal speed (<= 0 means uncapped)
	maxSteerAngle   float64 // Maximum steering lock (radians)
	downforceCoeff  float64 // Aerodynamic downforce coefficient

	// Driver controls & simulated drivetrain telemetry
	throttleInput  float64 // [-1..1]
	brakeInput     float64 // [0..1]
	steerInput     float64 // [-1..+1] target steer
	currentSteer   float64 // [-1..+1] smoothed steer state
	currentDrive   float64 // [-1..+1] smoothed drive input to prevent 1-frame torque spikes
	handbrakeInput bool

	halfWidth    float64
	frontDist    float64
	rearDist     float64
	downDist     float64
	wheels       *WheelsStore
	transmission *Transmission
	engine       *Engine
	differential *Differential
	antiRollBar  *AntiRollBar

	absEnabled bool
	ebdEnabled bool

	// Scratch structures to guarantee zero heap allocations in Update
	qChassisScratch *aabb.Quaternion
}

// vehicleMaxTiltVel and vehicleMaxYawVel cap vehicle angular velocity during extreme maneuvers.
const (
	// High-speed maneuvers, ramp launches, and rollovers need higher angular caps than props/ragdolls.
	vehicleMaxTiltVel = 8.0
	vehicleMaxYawVel  = 10.0
)

// NewVehicle creates a raycast-based vehicle for the given chassis entity and tuning parameters.
// It applies vehicle angular limits and initializes raycasting, wheel storage, and drivetrain settings.
func NewVehicle(entity *rigid_body.Entity, raycastFn RaycastFn, maxEngineTorque, maxBrakeTorque, maxSteerAngle, antiRollBarStiffness, downforceCoeff float64) *Vehicle {
	entity.SetAngularVelocityLimits(vehicleMaxTiltVel, vehicleMaxYawVel)
	engine := NewEngine()
	wheels := NewWheelsStore()
	differential := NewDifferential(wheels, 0.35, 0.25, 0.65)
	transmission := NewTransmission(engine, _gearTopFractions, _gearTorqueMults, _gearRatios, reverseRatio, finalDrive)
	transmission.SetPeakEngineTorque(maxEngineTorque)
	antiRollBar := NewAntiRollBar(wheels, antiRollBarStiffness)

	rv := &Vehicle{
		entity:          entity,
		raycastFn:       raycastFn,
		maxEngineTorque: maxEngineTorque,
		maxBrakeTorque:  maxBrakeTorque,
		maxSteerAngle:   maxSteerAngle,
		downforceCoeff:  downforceCoeff,
		qChassisScratch: aabb.NewQuaternionIdentity(),
		wheels:          wheels,
		transmission:    transmission,
		engine:          engine,
		differential:    differential,
		antiRollBar:     antiRollBar,
		absEnabled:      true,
		ebdEnabled:      true,
	}
	return rv
}

// Setup derives wheel placement offsets from the chassis size and configured distance scales.
func (v *Vehicle) Setup(wheelHalfWidthScale, wheelFrontDistScale, wheelRearDistScale, wheelDownDist float64) {
	width, height, _ := v.entity.GetSize()
	// Vehicle placement derived from chassis size and config (X = forward length, Y = lateral width).
	v.halfWidth = height * wheelHalfWidthScale
	v.frontDist = width * wheelFrontDistScale
	v.rearDist = width * wheelRearDistScale
	v.downDist = -wheelDownDist // Wheels hang below chassis
}

// AddWheel creates and registers a wheel at the configured front or rear and left or right chassis offset.
// It updates the wheel count, recalculates drive wheel count, and returns the new wheel.
func (v *Vehicle) AddWheel(radius, restLength, maxTravel, stiffness, dampingComp, dampingReb, frictionSlip, corneringStiffness, brakeBias float64, isFront, isLeft, isSteerable, isDrive bool) *Wheel {
	longX := v.frontDist
	latY := v.halfWidth
	if !isFront {
		longX = -v.rearDist
	}
	if !isLeft {
		latY = -v.halfWidth
	}
	wheel := NewWheel(v.raycastFn, longX, latY, v.downDist, radius, restLength, maxTravel, stiffness, dampingComp, dampingReb, frictionSlip, corneringStiffness, brakeBias, isFront, isSteerable, isDrive)
	wheel.brake.SetABSEnabled(v.absEnabled)
	wheel.brake.SetEBDEnabled(v.ebdEnabled)
	v.wheels.AddWheel(wheel)
	return wheel
}

// Finalize aligns the vehicle chassis to its wheels by raycasting downward and lowering it as needed.
// Finalize also resets chassis rotation to keep the vehicle level for stable suspension.
func (v *Vehicle) Finalize() {
	v.wheels.Finalize()

	cx, cy, cz := v.entity.GetCenter()
	maxRequiredDrop := 0.0
	wheelsLen := v.wheels.GetWheelsLen()

	staticWheelLoad := (v.entity.GetMass() * v.entity.GetGForce()) / float64(wheelsLen)
	for id := range wheelsLen {
		wheel := v.wheels.GetWheelAt(id)
		wheel.suspension.EnsureSupportForWeight(staticWheelLoad)
		if staticWheelLoad > 100.0 {
			wheel.referenceLoad = staticWheelLoad
		}
	}

	for id := range wheelsLen {
		wheel := v.wheels.GetWheelAt(id)
		hx, hy, hz := wheel.GetHardpoint()
		// Mount point in world space (chassis is axis-aligned at spawn).
		mountX, mountY, mountZ := cx+hx, cy+hy, cz+hz
		// Cast ray down from this wheel mount.
		hitDist, _, _, _, hit := v.raycastFn(mountX, mountY, mountZ, 0, 0, -1, wheel.GetMaxDropDist())
		if !hit {
			continue
		}
		targetHitDist := wheel.GetTargetHitDist()
		dropAmount := hitDist - targetHitDist
		if dropAmount > maxRequiredDrop {
			maxRequiredDrop = dropAmount
		}
	}

	// Drop chassis by the maximum required amount so all wheels are on the ground.
	if maxRequiredDrop > 0 {
		targetZ := cz - maxRequiredDrop
		v.entity.BoundingBox.MoveCenterTo(cx, cy, targetZ)
	}

	// Force chassis to be horizontal (no pitch/roll) to ensure stable suspension.
	// This prevents the vehicle from being tilted due to BSP geometry or model misalignment.
	v.entity.SetRotationQuaternion(0, 0, 0, 1) // Identity quaternion: no rotation
}

// GetWheels returns the wheel collection attached to the vehicle.
func (v *Vehicle) GetWheels() *WheelsStore {
	return v.wheels
}

func (v *Vehicle) GetDifferential() *Differential {
	return v.differential
}

// SetABSEnabled enables or disables ABS slip modulation across all wheels.
func (v *Vehicle) SetABSEnabled(enabled bool) {
	v.absEnabled = enabled
	n := v.wheels.GetWheelsLen()
	for i := range n {
		v.wheels.GetWheelAt(i).brake.SetABSEnabled(enabled)
	}
}

// IsABSEnabled reports whether ABS is enabled on the vehicle.
func (v *Vehicle) IsABSEnabled() bool {
	return v.absEnabled
}

// SetEBDEnabled enables or disables EBD load-proportional brake distribution across all wheels.
func (v *Vehicle) SetEBDEnabled(enabled bool) {
	v.ebdEnabled = enabled
	n := v.wheels.GetWheelsLen()
	for i := range n {
		v.wheels.GetWheelAt(i).brake.SetEBDEnabled(enabled)
	}
}

// IsEBDEnabled reports whether EBD is enabled on the vehicle.
func (v *Vehicle) IsEBDEnabled() bool {
	return v.ebdEnabled
}

// SetDifferential configures AWD front torque bias and front/rear axle lock ratios [0..1].
func (v *Vehicle) SetDifferential(frontBias, frontLock, rearLock float64) {
	v.differential.SetFrontBias(frontBias)
	v.differential.SetLock(frontLock, rearLock)
}

// SetSuspensionGeometry configures motion ratio, progressive spring rate, and bump stop per axle.
func (v *Vehicle) SetSuspensionGeometry(isFront bool, motionRatio, progressiveCoeff, bumpStopStart, bumpStopStiffness float64) {
	n := v.wheels.GetWheelsLen()
	for i := range n {
		w := v.wheels.GetWheelAt(i)
		if w.isFront == isFront {
			w.suspension.SetGeometry(motionRatio, progressiveCoeff, bumpStopStart, bumpStopStiffness)
		}
	}
}

// SetSuspensionKinematics configures travel-dependent camber, motion ratio, and instant-center curves per axle.
func (v *Vehicle) SetSuspensionKinematics(isFront bool, staticCamber, camberGain, motionRatioSlope, antiSquatSlope, rollCenterSlope float64) {
	n := v.wheels.GetWheelsLen()
	for i := range n {
		w := v.wheels.GetWheelAt(i)
		if w.isFront == isFront {
			w.suspension.SetKinematics(staticCamber, camberGain, motionRatioSlope, antiSquatSlope, rollCenterSlope)
		}
	}
}

// GetChassis returns the rigid body entity used as the vehicle chassis.
func (v *Vehicle) GetChassis() *rigid_body.Entity {
	return v.entity
}

// GetWheelAt returns the wheel at index i, or nil if i is out of range.
func (v *Vehicle) GetWheelAt(i int) *Wheel {
	return v.wheels.GetWheelAt(i)
}

// WheelsLen returns the number of wheels currently attached to the vehicle.
func (v *Vehicle) WheelsLen() int {
	return v.wheels.GetWheelsLen()
}

// GetEntity returns the rigid body entity associated with the vehicle.
func (v *Vehicle) GetEntity() *rigid_body.Entity {
	return v.entity
}

// SetBrake sets the service brake input, clamping brake to the range [0, 1].
func (v *Vehicle) SetBrake(brake float64) {
	v.brakeInput = math.Max(0.0, math.Min(1.0, brake))
}

// SetSteer sets the steering input, clamping steer to the range [-1, 1].
func (v *Vehicle) SetSteer(steer float64) {
	v.steerInput = math.Max(-1.0, math.Min(1.0, steer))
}

// SetHandbrake engages or releases the vehicle handbrake.
func (v *Vehicle) SetHandbrake(engaged bool) {
	v.handbrakeInput = engaged
}

// SetMaxEngineTorque sets the vehicle's peak engine torque in newton-meters.
func (v *Vehicle) SetMaxEngineTorque(torque float64) {
	v.maxEngineTorque = torque
	v.transmission.SetPeakEngineTorque(torque)
}

// SetMaxBrakeTorque sets the vehicle's maximum service brake torque in N*m.
func (v *Vehicle) SetMaxBrakeTorque(torque float64) {
	v.maxBrakeTorque = torque
}

// SetMaxSpeed configures the maximum forward longitudinal speed (<= 0 disables the cap).
func (v *Vehicle) SetMaxSpeed(speed float64) {
	v.maxSpeed = speed
}

// GetGear returns the current simulated gear (-1 = reverse, 0 = neutral, 1..5 = forward).
func (v *Vehicle) GetGear() int {
	return v.transmission.GetGear()
}

// GetRPM returns the normalized engine RPM in [0.2..1.0].
func (v *Vehicle) GetRPM() float64 {
	return v.engine.GetRPM()
}

// SetMaxSteerAngle sets the maximum steering lock angle in radians.
func (v *Vehicle) SetMaxSteerAngle(rad float64) {
	v.maxSteerAngle = rad
}

// SetAntiRollBarStiffness sets the anti-roll bar coupling stiffness in newtons per meter.
func (v *Vehicle) SetAntiRollBarStiffness(stiffness float64) {
	v.antiRollBar.SetStiffness(stiffness)
}

// SetOrientation sets the vehicle chassis rotation from yaw, pitch, and roll Euler angles in radians.
func (v *Vehicle) SetOrientation(yaw, pitch, roll float64) {
	// Convert Euler angles to quaternion and apply to the entity.
	q := aabb.QuaternionFromEuler(yaw, pitch, roll)
	qx, qy, qz, qw := q.Get()
	v.entity.SetRotationQuaternion(qx, qy, qz, qw)
}

// SetThrottle sets the vehicle throttle input, clamped to the range [-1, 1] (negative = reverse).
func (v *Vehicle) SetThrottle(throttle float64) {
	v.throttleInput = math.Max(-1.0, math.Min(1.0, throttle))
}

// Update advances the vehicle simulation by dt, applying inputs, suspension, tire forces, and downforce.
func (v *Vehicle) Update(dt float64) {
	if dt <= 0.0 || v.wheels.GetWheelsLen() == 0 {
		return
	}

	qChassis := v.entity.GetQRotation()
	v.qChassisScratch.CopyFrom(qChassis)

	// Chassis local axes transformed to world space:
	// a0: forward longitudinal (+X)
	// a1: lateral left (+Y)
	// a2: vertical upward (+Z)
	a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z := qChassis.ToAxes()
	cx, cy, cz := v.entity.GetCenter()
	vx, vy, vz := v.entity.GetVelocity()
	wx, wy, wz := v.entity.GetAngularVelocity()

	// Distribute driver inputs across wheels (service brake transitions to reverse near zero forward speed).
	const reverseEngageSpeed = 2.0
	const reverseTorqueRatio = 0.65

	forwardSpeed := vx*a0x + vy*a0y + vz*a0z
	driveInput := v.throttleInput
	brakeInput := v.brakeInput

	if brakeInput > 0.0 && driveInput <= 0.001 {
		if forwardSpeed <= reverseEngageSpeed {
			driveInput = -brakeInput * reverseTorqueRatio
			brakeInput = 0.0
		}
	} else if driveInput > 0.0 && forwardSpeed < -8.0 {
		// At high backward speed, apply service brakes first until slowed to -8.0,
		// then allow 1st-gear forward drive to engage smoothly without requiring a full stop.
		brakeInput = math.Max(brakeInput, driveInput)
		driveInput = 0.0
	}

	// Smooth drive input slew when ramping throttle; immediately zero out when releasing,
	// braking, or reversing direction so the previous direction never stays accelerated.
	const driveSlewRate = 5.0
	if driveInput == 0.0 || brakeInput > 0.0 || driveInput*v.currentDrive < 0.0 {
		v.currentDrive = 0.0
	}
	maxDriveStep := driveSlewRate * dt
	driveDelta := driveInput - v.currentDrive
	if driveDelta > maxDriveStep {
		driveDelta = maxDriveStep
	} else if driveDelta < -maxDriveStep {
		driveDelta = -maxDriveStep
	}
	v.currentDrive += driveDelta
	effectiveDrive := v.currentDrive
	if driveInput == 0.0 || brakeInput > 0.0 {
		effectiveDrive = 0.0
		v.currentDrive = 0.0
	}

	var avgDriveOmega float64
	driveWheelCount := v.wheels.GetWheelsDriveLen()

	if driveWheelCount > 0 {
		for i := range driveWheelCount {
			wheel := v.wheels.GetWheelDriveAt(i)
			avgDriveOmega += wheel.GetAngularVelocity()
		}
		avgDriveOmega /= float64(driveWheelCount)
	}
	axleTorque := v.transmission.ComputeAxleTorque(dt, effectiveDrive, v.maxEngineTorque, forwardSpeed, avgDriveOmega, v.maxSpeed)

	// Smooth steering slew toward target steerInput to avoid abrupt 1-frame snap oscillations
	const steerSlewRate = 10.0
	maxSteerStep := steerSlewRate * dt
	steerDelta := v.steerInput - v.currentSteer
	if steerDelta > maxSteerStep {
		steerDelta = maxSteerStep
	} else if steerDelta < -maxSteerStep {
		steerDelta = -maxSteerStep
	}
	v.currentSteer += steerDelta

	steeringAngle := v.currentSteer * v.maxSteerAngle
	wheelbase := v.frontDist + v.rearDist
	wheelsLen := v.wheels.GetWheelsLen()

	for i := range wheelsLen {
		wheel := v.wheels.GetWheelAt(i)
		wheel.SetSteeringAngle(computeAckermannAngle(steeringAngle, wheelbase, v.halfWidth, wheel.hardpointY))
		wheel.SetBrake(brakeInput, v.maxBrakeTorque, v.handbrakeInput)
	}

	// Perform suspension raycasts and compute spring compression
	for i := range wheelsLen {
		wheel := v.wheels.GetWheelAt(i)
		wheel.ComputeSpringCompression(dt, cx, cy, cz, a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z)
	}

	// Apply Anti-Roll Bar coupling directly at chassis hardpoints
	v.antiRollBar.Compute(v.entity, cx, cy, cz, a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z)

	// Distribute physical drivetrain axle torque across driven axles and left/right wheels
	if v.maxSpeed > 0.0 && driveWheelCount > 0 && axleTorque > 0.0 {
		var avgWheelSpeed float64
		for i := range driveWheelCount {
			wheel := v.wheels.GetWheelDriveAt(i)
			avgWheelSpeed += wheel.GetAngularVelocity() * wheel.GetRadius()
		}
		avgWheelSpeed /= float64(driveWheelCount)
		if avgWheelSpeed >= v.maxSpeed*0.95 {
			axleTorque = 0.0
		}
	}
	v.differential.Distribute(axleTorque)

	// Apply suspension normal forces to chassis
	for i := range wheelsLen {
		wheel := v.wheels.GetWheelAt(i)
		fx, fy, fz, mx, my, mz, ok := wheel.ComputeSuspensionForce(cx, cy, cz, a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z)
		if !ok {
			continue
		}
		v.entity.AddForceAtPoint(fx, fy, fz, mx, my, mz)
	}

	// Compute Tire Friction (Traction, Braking, Cornering Lateral Grip)
	for i := range wheelsLen {
		wheel := v.wheels.GetWheelAt(i)
		totalFx, totalFy, totalFz, hitPoint0, hitPoint1, ok := wheel.ComputeTireFriction(dt, cx, cy, cz, vx, vy, vz, wx, wy, wz, a0x, a0y, a0z, a1x, a1y, a1z)
		if !ok {
			continue
		}
		// Apply tire forces at the physical ground contact point
		v.entity.AddForceAtPoint(totalFx, totalFy, totalFz, hitPoint0, hitPoint1, wheel.GetHitPoint2())
		// Apply geometric suspension-link anti-squat / anti-dive & roll-center reaction couples along +a2
		hpX, hpY, _ := wheel.GetHardpoint()
		if antiF := wheel.GetAntiPitchForce(cz); antiF != 0.0 {
			v.entity.AddForceAtPoint(a2x*antiF, a2y*antiF, a2z*antiF, cx+hpX*a0x, cy+hpX*a0y, cz+hpX*a0z)
			v.entity.AddForce(-a2x*antiF, -a2y*antiF, -a2z*antiF)
		}
		if rcF := wheel.GetRollCenterForce(cz); rcF != 0.0 {
			v.entity.AddForceAtPoint(a2x*rcF, a2y*rcF, a2z*rcF, cx+hpY*a1x, cy+hpY*a1y, cz+hpY*a1z)
			v.entity.AddForce(-a2x*rcF, -a2y*rcF, -a2z*rcF)
		}
		wheel.ComputeRollingVisualRotationAngle(dt)
	}

	// Aerodynamic Downforce applied as a chassis force along -a2 so it loads suspensions at speed.
	curVx, curVy, curVz := v.entity.GetVelocity()
	speedSq := curVx*curVx + curVy*curVy + curVz*curVz
	if speedSq > 25.0 && v.downforceCoeff > 0.0 {
		downforce := v.downforceCoeff * speedSq
		v.entity.AddForce(-a2x*downforce, -a2y*downforce, -a2z*downforce)
	}
}

// computeAckermannAngle calculates inner/outer wheel steering angles from wheelbase and half-track width.
func computeAckermannAngle(baseAngle, wheelbase, halfWidth, hardpointY float64) float64 {
	absAngle := math.Abs(baseAngle)
	if absAngle <= 1e-5 || wheelbase <= 1e-4 || halfWidth <= 1e-4 {
		return baseAngle
	}
	turnRadius := wheelbase / math.Tan(absAngle)
	isInner := (baseAngle > 0.0 && hardpointY > 0.0) || (baseAngle < 0.0 && hardpointY < 0.0)
	var wheelAngle float64
	if isInner {
		denom := math.Max(turnRadius-halfWidth, 0.25)
		wheelAngle = math.Atan2(wheelbase, denom)
	} else {
		wheelAngle = math.Atan2(wheelbase, turnRadius+halfWidth)
	}
	return math.Copysign(wheelAngle, baseAngle)
}
