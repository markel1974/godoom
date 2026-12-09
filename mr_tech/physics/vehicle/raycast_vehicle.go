package vehicle

import (
	"fmt"
	"math"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

// RaycastFn defines the ray-testing signature against the physical world geometry.
// fromX, fromY, fromZ: ray origin.
// dirX, dirY, dirZ: normalized ray direction.
// maxDist: maximum raycast penetration distance.
// Returns: hit distance, surface normal (nx, ny, nz), and whether a hit occurred.
type RaycastFn func(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist float64) (dist float64, nx, ny, nz float64, hit bool)

// DriveType specifies which axles receive engine drive torque.

// RaycastVehicle implements a 4-wheel (or N-wheel) raycast car dynamics simulator.
// It applies suspension spring-damper forces, longitudinal traction/braking, lateral cornering
// and anti-roll bar distribution directly to an underlying 6-DoF rigid-body Entity.
type RaycastVehicle struct {
	entity    *rigid_body.Entity
	wheels    []*Wheel
	wheelsLen int
	raycastFn RaycastFn

	// Drivetrain configuration
	maxEngineTorque      float64 // Peak engine torque in N*m
	maxBrakeTorque       float64 // Peak service brake torque in N*m
	maxSteerAngle        float64 // Maximum steering lock (radians)
	antiRollBarStiffness float64 // Anti-roll bar coupling stiffness (N/m)
	downforceCoeff       float64 // Aerodynamic downforce coefficient
	driveWheelCount      int

	// Driver controls
	throttleInput  float64 // [0..1]
	brakeInput     float64 // [0..1]
	steerInput     float64 // [-1..+1]
	handbrakeInput bool
	configWheels   []*config.WheelSpec

	// Scratch structures to guarantee zero heap allocations in Update
	qChassisScratch *aabb.Quaternion
}

const (
	// High-speed maneuvers, ramp launches, and rollovers need higher angular caps than props/ragdolls.
	vehicleMaxTiltVel = 8.0
	vehicleMaxYawVel  = 10.0
)

// NewRaycastVehicle creates a vehicle bound to the dynamic chassis entity with raycast terrain queries.
func NewRaycastVehicle(entity *rigid_body.Entity, raycastFn RaycastFn, maxEngineTorque, maxBrakeTorque, maxSteerAngle, antiRollBarStiffness, downforceCoeff float64) *RaycastVehicle {
	entity.SetAngularVelocityLimits(vehicleMaxTiltVel, vehicleMaxYawVel)
	rv := &RaycastVehicle{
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
	}
	return rv
}

// AddWheel appends wheel to the vehicle and returns its index.
func (v *RaycastVehicle) AddWheel(hx, hy, hz float64, radius, restLength, maxTravel float64, stiffness, dampingComp, dampingReb float64, frictionSlip, corneringStiffness float64, isFront, isSteerable, isDrive bool) *Wheel {
	wheel := NewWheel(v.raycastFn, hx, hy, hz, radius, restLength, maxTravel, stiffness, dampingComp, dampingReb, frictionSlip, corneringStiffness, isFront, isSteerable, isDrive)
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

// GetChassis returns the chassis rigid body entity.
func (v *RaycastVehicle) GetChassis() *rigid_body.Entity {
	return v.entity
}

// GetWheelAt returns the wheel at index i.
func (v *RaycastVehicle) GetWheelAt(i int) *Wheel {
	if i < 0 || i >= v.wheelsLen {
		return nil
	}
	return v.wheels[i]
}

// WheelsLen returns the total number of wheels.
func (v *RaycastVehicle) WheelsLen() int {
	return v.wheelsLen
}

// GetEntity returns the chassis rigid-body entity.
func (v *RaycastVehicle) GetEntity() *rigid_body.Entity {
	return v.entity
}

// SetBrake sets the service brake pedal input in range [0..1].
func (v *RaycastVehicle) SetBrake(brake float64) {
	v.brakeInput = math.Max(0.0, math.Min(1.0, brake))
}

// SetSteer sets the steering wheel input in range [-1..+1] (negative = right, positive = left).
func (v *RaycastVehicle) SetSteer(steer float64) {
	v.steerInput = math.Max(-1.0, math.Min(1.0, steer))
}

// SetHandbrake engages or releases the emergency handbrake on rear wheels.
func (v *RaycastVehicle) SetHandbrake(engaged bool) {
	v.handbrakeInput = engaged
}

// SetMaxEngineTorque configures the peak engine output torque.
func (v *RaycastVehicle) SetMaxEngineTorque(torque float64) {
	v.maxEngineTorque = torque
}

// SetMaxBrakeTorque configures the peak service brake torque.
func (v *RaycastVehicle) SetMaxBrakeTorque(torque float64) {
	v.maxBrakeTorque = torque
}

// SetMaxSteerAngle configures the maximum wheel steering lock in radians.
func (v *RaycastVehicle) SetMaxSteerAngle(rad float64) {
	v.maxSteerAngle = rad
}

// SetAntiRollBarStiffness sets the anti-roll torsion bar coupling force.
func (v *RaycastVehicle) SetAntiRollBarStiffness(stiffness float64) {
	v.antiRollBarStiffness = stiffness
}

// SetOrientation sets the vehicle's orientation using Euler angles (yaw, pitch, roll) in radians.
// This updates the chassis entity's rotation quaternion.
func (v *RaycastVehicle) SetOrientation(yaw, pitch, roll float64) {
	// Convert Euler angles to quaternion and apply to the entity.
	q := aabb.QuaternionFromEuler(yaw, pitch, roll)
	qx, qy, qz, qw := q.Get()
	v.entity.SetRotationQuaternion(qx, qy, qz, qw)
}

// SetThrottle sets the accelerator pedal input in range [0..1].
func (v *RaycastVehicle) SetThrottle(throttle float64) {
	v.throttleInput = math.Max(0.0, math.Min(1.0, throttle))
}

// Update advances the vehicle simulation by dt seconds.
// It executes raycasts, computes suspension reaction, tire friction (traction and cornering),
// anti-roll bar forces, and integrates wheel visuals without heap allocations.
func (v *RaycastVehicle) Update(dt float64) {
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

	//if v.throttleInput > 0 {
	//	fmt.Printf("[CHASSIS] center=(%.2f,%.2f,%.2f) vel=(%.2f,%.2f,%.2f)\n", cx, cy, cz, vx, vy, vz)
	//	fmt.Printf("a0=(%.3f,%.3f,%.3f) a1=(%.3f,%.3f,%.3f) a2=(%.3f,%.3f,%.3f)\n",
	//		a0x, a0y, a0z,
	//		a1x, a1y, a1z,
	//		a2x, a2y, a2z)
	//}

	// Debug: log steering input
	//if v.throttleInput > 0 || v.steerInput != 0.0 {
	//	fmt.Printf("[STEER] steerInput=%.2f maxSteerAngle=%.2f\n", v.steerInput, v.maxSteerAngle)
	//}

	// Distribute driver inputs across wheels
	steeringAngle := v.steerInput * v.maxSteerAngle
	torquePerWheel := 0.0
	if v.driveWheelCount > 0 {
		torquePerWheel = (v.throttleInput * v.maxEngineTorque) / float64(v.driveWheelCount)
	}

	for i := 0; i < v.wheelsLen; i++ {
		wheel := v.wheels[i]
		wheel.SetDriveTorque(torquePerWheel)
		wheel.SetSteeringAngle(steeringAngle)
		wheel.SetBrake(v.brakeInput, v.maxBrakeTorque, v.handbrakeInput)
	}

	// Perform suspension raycasts and compute spring compression
	for i := 0; i < v.wheelsLen; i++ {
		wheel := v.wheels[i]
		wheel.ComputeSpringCompression(dt, cx, cy, cz, a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z)
	}

	// Apply Anti-Roll Bar coupling (left vs right per axle)
	if v.antiRollBarStiffness > 0.0 && v.wheelsLen >= 4 {
		// Front axle
		v.applyAntiRollPair(v.wheels[0], v.wheels[1])
		// Rear axle
		v.applyAntiRollPair(v.wheels[v.wheelsLen-2], v.wheels[v.wheelsLen-1])
	}

	// Debug: log all wheel states after suspension calculation
	//if v.throttleInput > 0 {
	//	fmt.Printf("[WHEEL STATES] throttle=%.2f\n", v.throttleInput)
	//	for i := 0; i < v.wheelsLen; i++ {
	//		w := v.wheels[i]
	//		fmt.Printf("[WHEEL %d] contact=%v suspLen=%.2f comp=%.2f force=%.2f hardpoint=(%.2f,%.2f,%.2f)\n",
	//			i, w.inContact, w.suspensionLength, w.suspensionRestLength-w.suspensionLength, w.suspensionForce,
	//			w.hardpointX, w.hardpointY, w.hardpointZ)
	//	}
	//}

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
		// Apply tire forces at COM height (cz) to preserve yaw steering torque (rx*Fy - ry*Fx)
		// without inducing unrealistic wheelie pitch torque from high drive forces below COM.
		v.applyWorldForceAtPoint(totalFx, totalFy, totalFz, hitPoint0, hitPoint1, cz, cx, cy, cz)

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

// applyAntiRollPair applies torsion bar balancing between left and right wheels of one axle.
func (v *RaycastVehicle) applyAntiRollPair(wL, wR *Wheel) {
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

// applyWorldForceAtPoint applies a 3D force (fx, fy, fz) at world point (px, py, pz) to the vehicle chassis.
// The force is accumulated by the cinematic entity and integrated during its Update step.
func (v *RaycastVehicle) applyWorldForceAtPoint(fx, fy, fz, px, py, pz, cx, cy, cz float64) {
	ent := v.entity
	if v.throttleInput > 0 {
		fmt.Printf("Throttle input: %f, fx: %f, fy: %f, fz: %f\n", v.throttleInput, fx, fy, fz)
	}
	// Accumulate force and torque via the cinematic entity's force buffer.
	// Entity.AddForceAtPoint internally computes the lever arm from the entity's center of mass.
	ent.AddForceAtPoint(fx, fy, fz, px, py, pz)
}
