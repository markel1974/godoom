package vehicle

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

// RaycastFn casts a ray from a world point along a direction up to a maximum distance.
// It returns the hit distance, surface normal, and whether an intersection occurred.
type RaycastFn func(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist float64) (dist float64, nx, ny, nz float64, hit bool)

// DriveType specifies which axles receive engine drive torque.

// Vehicle simulates a wheeled vehicle using raycast suspension, tire friction, steering, braking, and drive forces.
type Vehicle struct {
	entity    *rigid_body.Entity
	wheels    []*Wheel
	wheelsLen int
	raycastFn RaycastFn

	// Drivetrain configuration
	maxEngineTorque      float64 // Peak engine torque in N*m
	maxBrakeTorque       float64 // Peak service brake torque in N*m
	maxSpeed             float64 // Maximum forward longitudinal speed (<= 0 means uncapped)
	maxSteerAngle        float64 // Maximum steering lock (radians)
	antiRollBarStiffness float64 // Anti-roll bar coupling stiffness (N/m)
	downforceCoeff       float64 // Aerodynamic downforce coefficient
	driveWheelCount      int

	// Driver controls & simulated drivetrain telemetry
	throttleInput  float64 // [-1..1]
	brakeInput     float64 // [0..1]
	steerInput     float64 // [-1..+1]
	handbrakeInput bool

	halfWidth float64
	frontDist float64
	rearDist  float64
	downDist  float64

	transmission *Transmission
	engine       *Engine

	// Scratch structures to guarantee zero heap allocations in Update
	qChassisScratch *aabb.Quaternion
}

// vehicleMaxTiltVel and vehicleMaxYawVel cap vehicle angular velocity during extreme maneuvers.
const (
	// High-speed maneuvers, ramp launches, and rollovers need higher angular caps than props/ragdolls.
	vehicleMaxTiltVel = 8.0
	vehicleMaxYawVel  = 10.0
	squatDiveFactor   = 0.0
)

// NewVehicle creates a raycast-based vehicle for the given chassis entity and tuning parameters.
// It applies vehicle angular limits and initializes raycasting, wheel storage, and drivetrain settings.
func NewVehicle(entity *rigid_body.Entity, raycastFn RaycastFn, maxEngineTorque, maxBrakeTorque, maxSteerAngle, antiRollBarStiffness, downforceCoeff float64) *Vehicle {
	entity.SetAngularVelocityLimits(vehicleMaxTiltVel, vehicleMaxYawVel)
	engine := NewEngine()
	rv := &Vehicle{
		entity:               entity,
		wheels:               make([]*Wheel, 0, 8),
		raycastFn:            raycastFn,
		maxEngineTorque:      maxEngineTorque,
		maxBrakeTorque:       maxBrakeTorque,
		maxSteerAngle:        maxSteerAngle,
		antiRollBarStiffness: antiRollBarStiffness,
		downforceCoeff:       downforceCoeff,
		driveWheelCount:      0,
		qChassisScratch:      aabb.NewQuaternionIdentity(),
		transmission:         NewTransmission(engine),
		engine:               engine,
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
func (v *Vehicle) AddWheel(radius, restLength, maxTravel float64, stiffness, dampingComp, dampingReb float64, frictionSlip, corneringStiffness float64, isFront, isLeft, isSteerable, isDrive bool) *Wheel {
	longX := v.frontDist
	latY := v.halfWidth
	if !isFront {
		longX = -v.rearDist
	}
	if !isLeft {
		latY = -v.halfWidth
	}
	wheel := NewWheel(v.wheelsLen, v.raycastFn, longX, latY, v.downDist, radius, restLength, maxTravel, stiffness, dampingComp, dampingReb, frictionSlip, corneringStiffness, isFront, isSteerable, isDrive)

	v.wheels = append(v.wheels, wheel)
	v.wheelsLen = len(v.wheels)

	v.driveWheelCount = 0
	for i := 0; i < v.wheelsLen; i++ {
		if v.wheels[i].IsDrive() {
			v.driveWheelCount++
		}
	}

	return wheel
}

// Finalize aligns the vehicle chassis to its wheels by raycasting downward and lowering it as needed.
// Finalize also resets chassis rotation to keep the vehicle level for stable suspension.
func (v *Vehicle) Finalize() {
	cx, cy, cz := v.entity.GetCenter()
	maxRequiredDrop := 0.0

	for _, wheel := range v.wheels {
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

// GetChassis returns the rigid body entity used as the vehicle chassis.
func (v *Vehicle) GetChassis() *rigid_body.Entity {
	return v.entity
}

// GetWheelAt returns the wheel at index i, or nil if i is out of range.
func (v *Vehicle) GetWheelAt(i int) *Wheel {
	if i < 0 || i >= v.wheelsLen {
		return nil
	}
	return v.wheels[i]
}

// WheelsLen returns the number of wheels currently attached to the vehicle.
func (v *Vehicle) WheelsLen() int {
	return v.wheelsLen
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
	v.antiRollBarStiffness = stiffness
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
	if dt <= 0.0 || v.wheelsLen == 0 {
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

	// Debug: log steering input
	//if v.throttleInput > 0 || v.steerInput != 0.0 {
	//	fmt.Printf("[STEER] steerInput=%.2f maxSteerAngle=%.2f\n", v.steerInput, v.maxSteerAngle)
	//}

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
	} else if driveInput > 0.0 && forwardSpeed < -reverseEngageSpeed {
		brakeInput = math.Max(brakeInput, driveInput)
		driveInput = 0.0
	}

	driveInput = v.transmission.Compute(driveInput, forwardSpeed, v.maxSpeed)

	steeringAngle := v.steerInput * v.maxSteerAngle
	torquePerWheel := 0.0
	if v.driveWheelCount > 0 {
		torquePerWheel = (driveInput * v.maxEngineTorque) / float64(v.driveWheelCount)
	}

	for i := 0; i < v.wheelsLen; i++ {
		wheel := v.wheels[i]
		wheel.SetDriveTorque(torquePerWheel)
		wheel.SetSteeringAngle(steeringAngle)
		wheel.SetBrake(brakeInput, v.maxBrakeTorque, v.handbrakeInput)
	}

	// Perform suspension raycasts and compute spring compression
	for i := 0; i < v.wheelsLen; i++ {
		wheel := v.wheels[i]
		wheel.ComputeSpringCompression(dt, cx, cy, cz, a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z)
		//if v.throttleInput > 0 {
		//	wheel.DebugSpringCompression()
		//}
	}

	// Apply Anti-Roll Bar coupling (left vs right per axle)
	if v.antiRollBarStiffness > 0.0 && v.wheelsLen >= 4 {
		v.applyAntiRollPair(v.wheels[0], v.wheels[1])                         // Front axle
		v.applyAntiRollPair(v.wheels[v.wheelsLen-2], v.wheels[v.wheelsLen-1]) // Rear axle
	}

	// Apply suspension normal forces to chassis
	for i := 0; i < v.wheelsLen; i++ {
		w := v.wheels[i]
		fx, fy, fz, mx, my, mz, ok := w.ComputeSuspensionForce(cx, cy, cz, a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z)
		if !ok {
			continue
		}
		v.applyWorldForceAtPoint(fx, fy, fz, mx, my, mz, cx, cy, cz)
	}

	// Compute Tire Friction (Traction, Braking, Cornering Lateral Grip)
	for i := 0; i < v.wheelsLen; i++ {
		w := v.wheels[i]
		totalFx, totalFy, totalFz, hitPoint0, hitPoint1, ok := w.ComputeTireFriction(cx, cy, cz, vx, vy, vz, wx, wy, wz, a0x, a0y, a0z, a1x, a1y, a1z)
		if !ok {
			continue
		}
		//if v.throttleInput > 0 {
		//	w.DebugSteeringAngle()
		//	_, _, avz := v.entity.GetAngularVelocity()
		//	fmt.Printf("[CHASSIS] yawRate=%.6f\n", avz)
		//}

		// Apply tire forces with controlled longitudinal squat/dive (12% of vertical lever arm)
		// to transfer weight naturally during braking/acceleration without inducing wheelies.
		applyZ := cz + squatDiveFactor*(w.hitPoint[2]-cz)
		v.applyWorldForceAtPoint(totalFx, totalFy, totalFz, hitPoint0, hitPoint1, applyZ, cx, cy, cz)

		w.ComputeRollingVisualRotationAngle(dt)
	}

	// Debug: log chassis state before downforce
	//if v.throttleInput > 0 {
	//	curVx, curVy, curVz := v.entity.GetVelocity()
	//	avx, avy, avz := v.entity.GetAngularVelocity()
	//	fmt.Printf("[CHASSIS END] vel=(%.2f,%.2f,%.2f) angVel=(%.2f,%.2f,%.2f)\n", curVx, curVy, curVz, avx, avy, avz)
	//}

	// Aerodynamic Downforce (prevents high-speed takeoff over crests)
	curVx, curVy, curVz := v.entity.GetVelocity()
	speedSq := curVx*curVx + curVy*curVy + curVz*curVz
	if speedSq > 25.0 && v.downforceCoeff > 0.0 {
		if mass := v.entity.GetMass(); mass > 0.0 {
			downforceImp := v.downforceCoeff * speedSq * dt
			v.entity.SetV(curVx, curVy, curVz-downforceImp/mass)
		}
	}
}

// applyAntiRollPair transfers suspension force between paired wheels to resist chassis roll.
func (v *Vehicle) applyAntiRollPair(wL, wR *Wheel) {
	if !wL.inContact && !wR.inContact {
		return
	}
	travelL := 1.0
	if wL.inContact {
		travelL = (wL.suspensionLength - (wL.suspensionRestLength - wL.suspensionMaxTravel)) / (2.0 * wL.suspensionMaxTravel)
	}
	travelR := 1.0
	if wR.inContact {
		travelR = (wR.suspensionLength - (wR.suspensionRestLength - wR.suspensionMaxTravel)) / (2.0 * wR.suspensionMaxTravel)
	}

	diff := travelL - travelR
	antiRollForce := diff * v.antiRollBarStiffness
	if wL.inContact {
		wL.suspensionForce -= antiRollForce
		if wL.suspensionForce < 0.0 {
			wL.suspensionForce = 0.0
		}
	}
	if wR.inContact {
		wR.suspensionForce += antiRollForce
		if wR.suspensionForce < 0.0 {
			wR.suspensionForce = 0.0
		}
	}
}

// applyWorldForceAtPoint applies a world-space force at a world-space point on the vehicle chassis.
// The force is accumulated on the entity, including torque from the point's offset.
func (v *Vehicle) applyWorldForceAtPoint(fx, fy, fz, px, py, pz, cx, cy, cz float64) {
	ent := v.entity
	// Accumulate force and torque via the cinematic entity's force buffer.
	// Entity.AddForceAtPoint internally computes the lever arm from the entity's center of mass.
	ent.AddForceAtPoint(fx, fy, fz, px, py, pz)
}
