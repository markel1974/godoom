package vehicle

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

// vehicleMaxTiltVel and vehicleMaxYawVel cap vehicle angular velocity during extreme maneuvers.
const (
	// High-speed maneuvers, ramp launches, and rollovers need higher angular caps than props/ragdolls.
	vehicleMaxTiltVel = 8.0
	vehicleMaxYawVel  = 10.0
)

// DA FARE
//bracci multi-body rigidi
//temperatura/usura gomme
//vincoli cinematici rigidi sugli alberi del differenziale

// RaycastFn casts a ray from a world point along a direction up to a maximum distance.
// It returns the hit distance, surface normal, and whether an intersection occurred.
type RaycastFn func(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist float64) (dist float64, nx, ny, nz float64, hit bool)

// Vehicle simulates a wheeled vehicle using raycast suspension, tire friction, steering, braking, and drive forces.
type Vehicle struct {
	raycastFn RaycastFn
	// Driver controls & simulated drivetrain telemetry
	throttleInput     float64 // [-1..1]
	brakeInput        float64 // [0..1]
	steerInput        float64 // [-1..+1] target steer
	handbrakeInput    bool
	currentDriveInput float64 // [-1..+1] smoothed drive input to prevent 1-frame torque spikes
	halfWidth         float64
	frontDist         float64
	rearDist          float64
	downDist          float64
	driveSlewRate     float64
	wheelbase         float64
	axleLongOffsets   []float64 // Longitudinal X offset per axle index [0..N-1]
	ctx               *Context
	wheels            *WheelsStore
	transmission      *Transmission
	engine            *Engine
	differentials     *Differentials
	steer             *Steer
	aero              *Aerodynamics
}

// NewVehicle creates a raycast-based vehicle for the given chassis entity and tuning parameters.
// It applies vehicle angular limits and initializes raycasting, wheel storage, and drivetrain settings.
func NewVehicle(entity *rigid_body.Entity, raycastFn RaycastFn, wheels *WheelsStore, engine *Engine, transmission *Transmission, differentials *Differentials, steer *Steer, downforceCoeff, driveSlewRate float64) *Vehicle {
	entity.SetAngularVelocityLimits(vehicleMaxTiltVel, vehicleMaxYawVel)
	ctx := NewContext(entity)
	wheels.Mount(ctx)
	engine.Mount(ctx)
	transmission.Mount(ctx)
	steer.Mount(ctx)
	differentials.Mount(ctx)
	aero := NewAerodynamics(downforceCoeff*0.40, downforceCoeff*0.60, 0.004)
	aero.Mount(ctx)

	rv := &Vehicle{
		ctx:           ctx,
		raycastFn:     raycastFn,
		driveSlewRate: driveSlewRate,
		wheels:        wheels,
		transmission:  transmission,
		engine:        engine,
		differentials: differentials,
		steer:         steer,
		aero:          aero,
	}
	return rv
}

// Setup derives wheel placement offsets from the chassis size and configured distance scales.
func (v *Vehicle) Setup(wheelHalfWidthScale, wheelFrontDistScale, wheelRearDistScale, wheelDownDist float64) {
	ent := v.ctx.GetEntity()
	width, height, _ := ent.GetSize()
	// Vehicle placement derived from chassis size and config (X = forward length, Y = lateral width).
	v.halfWidth = height * wheelHalfWidthScale
	v.frontDist = width * wheelFrontDistScale
	v.rearDist = width * wheelRearDistScale
	v.downDist = -wheelDownDist // Wheels hang below chassis
	v.wheelbase = v.frontDist + v.rearDist

	// Initialize default longitudinal offsets across all configured axles (front -> intermediate -> rear)
	axleCount := len(v.differentials.GetContainer())
	if axleCount > 0 {
		v.axleLongOffsets = make([]float64, axleCount)
		if axleCount == 1 {
			v.axleLongOffsets[0] = v.frontDist
		} else {
			span := v.frontDist + v.rearDist
			denom := float64(axleCount - 1)
			for i := range axleCount {
				t := float64(i) / denom
				v.axleLongOffsets[i] = v.frontDist - t*span
			}
		}
	}
}

// SetAxleOffset assigns a specific longitudinal X offset (relative to chassis center) for the given axle index.
// It updates wheelbase from the span between the frontmost and rearmost configured axles.
func (v *Vehicle) SetAxleOffset(axle int, longOffset float64) {
	if axle < 0 {
		return
	}
	if axle >= len(v.axleLongOffsets) {
		grown := make([]float64, axle+1)
		copy(grown, v.axleLongOffsets)
		v.axleLongOffsets = grown
	}
	v.axleLongOffsets[axle] = longOffset
	v.recomputeWheelbase()
}

// SetAxleOffsets configures explicit longitudinal X offsets for axles 0..len(offsets)-1.
func (v *Vehicle) SetAxleOffsets(offsets []float64) {
	if len(offsets) == 0 {
		return
	}
	v.axleLongOffsets = make([]float64, len(offsets))
	copy(v.axleLongOffsets, offsets)
	v.recomputeWheelbase()
}

func (v *Vehicle) recomputeWheelbase() {
	if len(v.axleLongOffsets) < 2 {
		return
	}
	minX, maxX := v.axleLongOffsets[0], v.axleLongOffsets[0]
	for _, x := range v.axleLongOffsets[1:] {
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
	}
	v.wheelbase = maxX - minX
}

// AddWheel creates and registers a wheel at its axle's longitudinal offset (or front/rear fallback) and left/right lateral offset.
// It updates the wheel count, recalculates drive wheel count, and returns the new wheel.
func (v *Vehicle) AddWheel(wheel *Wheel, isFront, isLeft bool) *Wheel {
	longX := v.frontDist
	if !isFront {
		longX = -v.rearDist
	}
	if axleIdx := wheel.GetAxle(); axleIdx >= 0 && axleIdx < len(v.axleLongOffsets) {
		longX = v.axleLongOffsets[axleIdx]
	}
	latY := v.halfWidth
	if !isLeft {
		latY = -v.halfWidth
	}
	wheel.Mount(v.ctx, longX, latY, v.downDist)

	v.differentials.AddWheel(wheel, isLeft)

	v.wheels.AddWheel(wheel)
	return wheel
}

// Finalize aligns the vehicle chassis to its wheels by raycasting downward and lowering it as needed.
// Finalize also resets chassis rotation to keep the vehicle level for stable suspension.
func (v *Vehicle) Finalize() {
	v.wheels.Finalize()
	ent := v.ctx.GetEntity()
	cx, cy, cz := ent.GetCenter()
	maxRequiredDrop := 0.0
	wheelsLen := v.wheels.GetWheelsLen()

	staticWheelLoad := (ent.GetMass() * ent.GetGForce()) / float64(wheelsLen)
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
		ent.BoundingBox.MoveCenterTo(cx, cy, targetZ)
	}

	// Force chassis to be horizontal (no pitch/roll) to ensure stable suspension.
	// This prevents the vehicle from being tilted due model misalignment.
	ent.SetRotationQuaternion(0, 0, 0, 1) // Identity quaternion: no rotation
}

// GetWheels returns the wheel collection attached to the vehicle.
func (v *Vehicle) GetWheels() *WheelsStore {
	return v.wheels
}

// GetDifferential returns the differential for the given axle index, or nil if out of range.
func (v *Vehicle) GetDifferential(axle int) *Differential {
	return v.differentials.GetDifferential(axle)
}

// GetDifferentials returns all axle differentials configured on the vehicle.
func (v *Vehicle) GetDifferentials() []*Differential {
	return v.differentials.GetContainer()
}

// SetCenterLock sets the center axle-to-axle lock ratio, clamped to [0, 1].
func (v *Vehicle) SetCenterLock(lock float64) {
	v.differentials.SetCenterLock(lock)
}

// GetCenterLock returns the center axle-to-axle lock ratio.
func (v *Vehicle) GetCenterLock() float64 {
	return v.differentials.GetCenterLock()
}

// SetABSEnabled enables or disables anti-lock braking across all wheels.
func (v *Vehicle) SetABSEnabled(enabled bool) {
	v.wheels.SetABSEnabled(enabled)
}

// SetEBDEnabled enables or disables EBD load-proportional brake distribution across all wheels.
func (v *Vehicle) SetEBDEnabled(enabled bool) {
	v.wheels.SetEBDEnabled(enabled)
}

// SetDifferential configures AWD front torque bias and front/rear axle lock ratios [0..1].
func (v *Vehicle) SetDifferential(frontBias, frontLock, rearLock float64) {
	v.differentials.SetDifferential(frontBias, frontLock, rearLock)
}

// SetAxleDifferential configures the torque bias weight and lock ratio [0..1] for a specific axle index.
func (v *Vehicle) SetAxleDifferential(axle int, bias, lock float64) {
	v.differentials.SetAxle(axle, bias, lock)
}

// GetAerodynamics returns the vehicle's per-axle aerodynamics controller.
func (v *Vehicle) GetAerodynamics() *Aerodynamics {
	return v.aero
}

// SetAerodynamics configures separate front/rear downforce coefficients and quadratic drag.
func (v *Vehicle) SetAerodynamics(frontDownforce, rearDownforce, dragCoeff float64) {
	v.aero.SetDownforce(frontDownforce, rearDownforce)
	v.aero.SetDrag(dragCoeff)
}

// SetSuspensionGeometry configures motion ratio, progressive spring rate, and bump stop per axle.
func (v *Vehicle) SetSuspensionGeometry(isFront bool, motionRatio, progressiveCoeff, bumpStopStart, bumpStopStiffness float64) {
	v.wheels.SetSuspensionGeometry(isFront, motionRatio, progressiveCoeff, bumpStopStart, bumpStopStiffness)
}

// SetSuspensionKinematics configures travel-dependent camber, motion ratio, and instant-center curves per axle.
func (v *Vehicle) SetSuspensionKinematics(isFront bool, staticCamber, camberGain, motionRatioSlope, antiSquatSlope, rollCenterSlope float64) {
	v.wheels.SetSuspensionKinematics(isFront, staticCamber, camberGain, motionRatioSlope, antiSquatSlope, rollCenterSlope)
}

// GetChassis returns the rigid body entity used as the vehicle chassis.
func (v *Vehicle) GetChassis() *rigid_body.Entity {
	return v.ctx.GetEntity()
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
	return v.ctx.GetEntity()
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
	v.engine.SetMaxTorque(torque)
}

// SetMaxSpeed configures the maximum forward longitudinal speed (<= 0 disables the cap).
func (v *Vehicle) SetMaxSpeed(speed float64) {
	v.transmission.SetMaxSpeed(speed)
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
	v.steer.SetMaxSteerAngle(rad)
}

// SetAntiRollBarStiffness sets the anti-roll bar coupling stiffness in newtons per meter.
func (v *Vehicle) SetAntiRollBarStiffness(stiffness float64) {
	v.differentials.SetAntiRollBarStiffness(stiffness)
}

// SetOrientation sets the vehicle chassis rotation from yaw, pitch, and roll Euler angles in radians.
func (v *Vehicle) SetOrientation(yaw, pitch, roll float64) {
	v.ctx.SetOrientation(yaw, pitch, roll)
}

// SetThrottle sets the vehicle throttle input, clamped to the range [-1, 1] (negative = reverse).
func (v *Vehicle) SetThrottle(throttle float64) {
	v.throttleInput = math.Max(-1.0, math.Min(1.0, throttle))
}

// Update advances the vehicle simulation by dt, applying inputs, suspension, tire forces, and downforce.
func (v *Vehicle) Update(dt float64) {
	if dt <= 0.0 {
		return
	}
	if v.wheels.GetWheelsLen() == 0 {
		return
	}

	v.ctx.Compute(dt)

	a0x, a0y, a0z := v.ctx.GetAxes0()
	vx, vy, vz := v.ctx.GetVelocity()

	// Distribute driver inputs across wheels (service brake transitions to reverse near zero forward speed).
	forwardSpeed := vx*a0x + vy*a0y + vz*a0z
	driveInput := v.throttleInput
	brakeInput := v.brakeInput

	if brakeInput > 0.0 && driveInput <= 0.001 {
		if forwardSpeed <= v.transmission.GetReverseEngageSpeed() {
			driveInput = -brakeInput * v.transmission.GetReverseTorqueRatio()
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
	if driveInput == 0.0 || brakeInput > 0.0 || driveInput*v.currentDriveInput < 0.0 {
		v.currentDriveInput = 0.0
	}

	maxDriveStep := v.driveSlewRate * dt
	driveDelta := driveInput - v.currentDriveInput
	if driveDelta > maxDriveStep {
		driveDelta = maxDriveStep
	} else if driveDelta < -maxDriveStep {
		driveDelta = -maxDriveStep
	}
	v.currentDriveInput += driveDelta
	if driveInput == 0.0 || brakeInput > 0.0 {
		v.currentDriveInput = 0.0
	}

	avgDriveOmega, avgWheelSpeed := v.wheels.GetAverages()
	axleTorque := v.transmission.Compute(v.currentDriveInput, forwardSpeed, avgDriveOmega, avgWheelSpeed)
	steeringAngle := v.steer.Compute(v.steerInput)

	// Perform suspension raycasts and compute spring compression
	v.wheels.Prepare(steeringAngle, v.wheelbase, v.halfWidth, brakeInput, v.handbrakeInput)
	// Distribute physical drivetrain axle torque across driven axles and left/right wheels
	v.differentials.Compute(axleTorque)
	// Applies suspension, tire, anti-pitch, and roll-center forces for all wheels
	v.wheels.Compute()
	// Apply per-axle aerodynamic downforce and quadratic drag
	v.aero.Compute(v.frontDist, v.rearDist)
}
