package vehicle

import (
	"fmt"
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
	raycastFn      RaycastFn
	downforceCoeff float64 // Aerodynamic downforce coefficient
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
	ctx               *Context
	wheels            *WheelsStore
	transmission      *Transmission
	engine            *Engine
	differentials     []*Differential
	centerLock        float64
	axles             []*AntiRollBar
	steer             *Steer
}

// NewVehicle creates a raycast-based vehicle for the given chassis entity and tuning parameters.
// It applies vehicle angular limits and initializes raycasting, wheel storage, and drivetrain settings.
func NewVehicle(entity *rigid_body.Entity, raycastFn RaycastFn, wheels *WheelsStore, engine *Engine, transmission *Transmission, differentials []*Differential, axles []*AntiRollBar, steer *Steer, downforceCoeff, driveSlewRate float64) *Vehicle {
	entity.SetAngularVelocityLimits(vehicleMaxTiltVel, vehicleMaxYawVel)
	ctx := NewContext(entity)
	wheels.Mount(ctx)
	engine.Mount(ctx)
	transmission.Mount(ctx)
	steer.Mount(ctx)

	for _, d := range differentials {
		d.Mount(ctx)
	}
	for _, axle := range axles {
		axle.Mount(ctx)
	}

	rv := &Vehicle{
		ctx:            ctx,
		raycastFn:      raycastFn,
		downforceCoeff: downforceCoeff,
		driveSlewRate:  driveSlewRate,
		wheels:         wheels,
		transmission:   transmission,
		engine:         engine,
		differentials:  differentials,
		axles:          axles,
		steer:          steer,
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
}

// AddWheel creates and registers a wheel at the configured front or rear and left or right chassis offset.
// It updates the wheel count, recalculates drive wheel count, and returns the new wheel.
func (v *Vehicle) AddWheel(wheel *Wheel, isFront, isLeft bool) *Wheel {
	longX := v.frontDist
	latY := v.halfWidth
	if !isFront {
		longX = -v.rearDist
	}
	if !isLeft {
		latY = -v.halfWidth
	}
	wheel.Mount(v.ctx, longX, latY, v.downDist)

	axleIdx := wheel.GetAxle()
	if axleIdx >= 0 && axleIdx < len(v.axles) {
		v.axles[axleIdx].AddWheel(wheel, isLeft)
	} else {
		fmt.Println("Invalid axle index:", axleIdx)
	}
	if axleIdx >= 0 && axleIdx < len(v.differentials) {
		v.differentials[axleIdx].AddWheel(wheel, isLeft)
	} else {
		fmt.Println("Invalid differential axle index:", axleIdx)
	}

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
	if axle < 0 || axle >= len(v.differentials) {
		return nil
	}
	return v.differentials[axle]
}

// GetDifferentials returns all axle differentials configured on the vehicle.
func (v *Vehicle) GetDifferentials() []*Differential {
	return v.differentials
}

// SetCenterLock sets the center axle-to-axle lock ratio, clamped to [0, 1].
func (v *Vehicle) SetCenterLock(lock float64) {
	v.centerLock = clamp01(lock)
}

// GetCenterLock returns the center axle-to-axle lock ratio.
func (v *Vehicle) GetCenterLock() float64 {
	return v.centerLock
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
	if len(v.differentials) >= 2 {
		v.differentials[0].SetBias(frontBias)
		v.differentials[0].SetLock(frontLock)
		v.differentials[1].SetBias(1.0 - clamp01(frontBias))
		v.differentials[1].SetLock(rearLock)
	} else if len(v.differentials) == 1 {
		v.differentials[0].SetBias(1.0)
		v.differentials[0].SetLock(frontLock)
	}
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
	for _, axle := range v.axles {
		axle.SetStiffness(stiffness)
	}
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

	ent := v.ctx.GetEntity()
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
	// Apply Anti-Roll Bar coupling directly at chassis hardpoints
	for _, axle := range v.axles {
		axle.Compute()
	}
	// Distribute physical drivetrain axle torque across driven axles and left/right wheels
	v.ComputeDifferentials(axleTorque)
	// Applies suspension, tire, anti-pitch, and roll-center forces for all wheels
	v.wheels.Compute()

	// Aerodynamic Downforce applied as a chassis force along -a2 so it loads suspensions at speed.
	curVx, curVy, curVz := ent.GetVelocity()
	speedSq := curVx*curVx + curVy*curVy + curVz*curVz
	if speedSq > 25.0 && v.downforceCoeff > 0.0 {
		a2x, a2y, a2z := v.ctx.GetAxes2()
		downforce := v.downforceCoeff * speedSq
		ent.AddForce(-a2x*downforce, -a2y*downforce, -a2z*downforce)
	}
}

// ComputeDifferentials distributes totalTorque across all driven axle differentials using their bias
// weights and centerLock coupling, with zero heap allocations.
func (v *Vehicle) ComputeDifferentials(totalTorque float64) {
	centerLock := v.centerLock
	var firstDriven, secondDriven *Differential
	var drivenCount int
	var totalBias, totalLoad float64

	for _, d := range v.differentials {
		if d == nil {
			continue
		}
		load, _, count := d.AxleStats()
		if count == 0 {
			d.Compute(0.0)
			continue
		}
		drivenCount++
		if firstDriven == nil {
			firstDriven = d
		} else if secondDriven == nil {
			secondDriven = d
		}
		totalBias += d.bias
		totalLoad += load
	}

	if drivenCount == 0 {
		return
	}
	if drivenCount == 1 {
		if firstDriven != nil {
			firstDriven.Compute(totalTorque)
		}
		return
	}

	if drivenCount == 2 {
		if firstDriven == nil || secondDriven == nil {
			return
		}
		load0, spin0, _ := firstDriven.AxleStats()
		load1, spin1, _ := secondDriven.AxleStats()
		sumLoad := load0 + load1
		share0 := 0.5
		if totalBias > 1e-6 {
			share0 = firstDriven.bias / totalBias
		}
		var torque0, torque1 float64
		if centerLock > 0.0 && sumLoad > 1e-6 {
			// Kinematic center differential coupling: transfer torque from faster-spinning axle
			// to slower-spinning axle via viscous + torque-sensitive ramp locking, preserving totalTorque.
			deltaAxleOmega := spin1 - spin0
			viscousTransfer := centerLock * 18.0 * deltaAxleOmega
			rampTransfer := centerLock * 0.35 * math.Abs(totalTorque) * math.Tanh(deltaAxleOmega*0.5)
			loadBias := (load0/sumLoad - share0) * centerLock * totalTorque
			torque0 = totalTorque*share0 + viscousTransfer + rampTransfer + loadBias
			if totalTorque >= 0.0 {
				if torque0 < 0.0 {
					torque0 = 0.0
				} else if torque0 > totalTorque {
					torque0 = totalTorque
				}
			} else {
				if torque0 > 0.0 {
					torque0 = 0.0
				} else if torque0 < totalTorque {
					torque0 = totalTorque
				}
			}
			torque1 = totalTorque - torque0
		} else {
			torque0 = totalTorque * share0
			torque1 = totalTorque - torque0
		}
		firstDriven.Compute(torque0)
		secondDriven.Compute(torque1)
		return
	}

	// Multi-axle (3+ driven axles): distribute proportionally to normalized bias and load under centerLock
	invCount := 1.0 / float64(drivenCount)
	for _, d := range v.differentials {
		if d == nil {
			continue
		}
		load, _, count := d.AxleStats()
		if count == 0 {
			continue
		}
		share := invCount
		if totalBias > 1e-6 {
			share = d.bias / totalBias
		}
		if centerLock > 0.0 && totalLoad > 1e-6 {
			loadShare := load / totalLoad
			share = (1.0-centerLock)*share + centerLock*loadShare
		}
		d.Compute(totalTorque * share)
	}
}
