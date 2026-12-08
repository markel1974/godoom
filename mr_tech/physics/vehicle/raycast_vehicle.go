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
	driveType            config.DriveType
	maxEngineTorque      float64 // Peak engine torque in N*m
	maxBrakeTorque       float64 // Peak service brake torque in N*m
	maxSteerAngle        float64 // Maximum steering lock (radians)
	antiRollBarStiffness float64 // Anti-roll bar coupling stiffness (N/m)
	downforceCoeff       float64 // Aerodynamic downforce coefficient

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

// GetChassis returns the chassis rigid body entity.
func (v *RaycastVehicle) GetChassis() *rigid_body.Entity {
	return v.entity
}

// NewRaycastVehicle creates a vehicle bound to the dynamic chassis entity with raycast terrain queries.
func NewRaycastVehicle(entity *rigid_body.Entity, spec *config.VehicleSpec, raycastFn RaycastFn) *RaycastVehicle {
	entity.SetAngularVelocityLimits(vehicleMaxTiltVel, vehicleMaxYawVel)
	rv := &RaycastVehicle{
		entity:               entity,
		wheels:               make([]*Wheel, 0, 8),
		raycastFn:            raycastFn,
		driveType:            spec.DriveType,
		maxEngineTorque:      spec.MaxEngineTorque,
		maxBrakeTorque:       spec.MaxBrakeTorque,
		maxSteerAngle:        spec.MaxSteerAngle,
		antiRollBarStiffness: spec.AntiRollBarStiffness,
		downforceCoeff:       spec.DownforceCoeff,
		configWheels:         spec.Wheels,
		qChassisScratch:      aabb.NewQuaternionIdentity(),
	}
	return rv
}

// Setup configures a default four-wheel rear-drive sedan layout using the given wheel placement offsets.
// frontDist is positive toward the front axle (+X), rearDist is positive toward the rear axle
// (stored as negative local X), and halfWidth is positive toward left (+Y) and negative toward right (-Y).
func (v *RaycastVehicle) Setup(halfWidth, frontDist, rearDist, downDist float64) {
	for _, wheel := range v.configWheels {
		longX := frontDist
		latY := halfWidth
		if !wheel.IsFront {
			longX = -rearDist
		}
		if !wheel.IsLeft {
			latY = -halfWidth
		}
		v.AddWheel(longX, latY, downDist, wheel.Radius, wheel.RestLen, wheel.MaxTravel, wheel.Stiffness, wheel.DampComp, wheel.DampReb, wheel.Grip, wheel.CornerStiff, wheel.IsFront, wheel.IsSteerable, wheel.IsDrive)
	}
}

// AddWheel attaches a new wheel to the vehicle chassis at local position (hx, hy, hz).
func (v *RaycastVehicle) AddWheel(hx, hy, hz float64, radius, restLength, maxTravel float64, stiffness, dampingComp, dampingReb float64, frictionSlip, corneringStiffness float64, isFront, isSteerable, isDrive bool) int {
	w := NewWheel(hx, hy, hz, radius, restLength, maxTravel, stiffness, dampingComp, dampingReb, frictionSlip, corneringStiffness, isFront, isSteerable, isDrive)
	v.wheels = append(v.wheels, w)
	v.wheelsLen = len(v.wheels)
	return v.wheelsLen - 1
}

// GetWheel returns the wheel at index i.
func (v *RaycastVehicle) GetWheel(i int) *Wheel {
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

// SetDriveType sets the vehicle drivetrain layout (RWD, FWD, AWD).
func (v *RaycastVehicle) SetDriveType(dt config.DriveType) {
	v.driveType = dt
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

	if v.throttleInput > 0 {
		fmt.Printf("[CHASSIS] center=(%.2f,%.2f,%.2f) vel=(%.2f,%.2f,%.2f)\n", cx, cy, cz, vx, vy, vz)
		fmt.Printf("a0=(%.3f,%.3f,%.3f) a1=(%.3f,%.3f,%.3f) a2=(%.3f,%.3f,%.3f)\n",
			a0x, a0y, a0z,
			a1x, a1y, a1z,
			a2x, a2y, a2z)
	}

	// Debug: log steering input
	if v.throttleInput > 0 || v.steerInput != 0.0 {
		fmt.Printf("[STEER] steerInput=%.2f maxSteerAngle=%.2f\n", v.steerInput, v.maxSteerAngle)
	}

	// Distribute driver inputs across wheels
	driveWheelCount := 0
	for i := 0; i < v.wheelsLen; i++ {
		w := v.wheels[i]
		isDrive := false
		switch v.driveType {
		case config.DriveRearWheel:
			isDrive = !w.IsFront
		case config.DriveFrontWheel:
			isDrive = w.IsFront
		case config.DriveAllWheel:
			isDrive = true
		}
		w.IsDrive = isDrive
		if isDrive {
			driveWheelCount++
		}

		if w.IsSteerable {
			w.SteeringAngle = v.steerInput * v.maxSteerAngle
		} else {
			w.SteeringAngle = 0.0
		}

		// Brake distribution: 60% front, 40% rear for natural pitch balance
		brakeBias := 0.60
		if !w.IsFront {
			brakeBias = 0.40
		}
		w.BrakeTorque = v.brakeInput * v.maxBrakeTorque * brakeBias
		w.Handbrake = v.handbrakeInput && !w.IsFront
	}

	torquePerWheel := 0.0
	if driveWheelCount > 0 {
		torquePerWheel = (v.throttleInput * v.maxEngineTorque) / float64(driveWheelCount)
	}
	for i := 0; i < v.wheelsLen; i++ {
		w := v.wheels[i]
		if w.IsDrive {
			w.DriveTorque = torquePerWheel
		} else {
			w.DriveTorque = 0.0
		}
	}

	// Perform suspension raycasts and compute spring compression
	for i := 0; i < v.wheelsLen; i++ {
		w := v.wheels[i]

		// Mount point in world space
		mx := cx + w.HardpointX*a0x + w.HardpointY*a1x + w.HardpointZ*a2x
		my := cy + w.HardpointX*a0y + w.HardpointY*a1y + w.HardpointZ*a2y
		mz := cz + w.HardpointX*a0z + w.HardpointY*a1z + w.HardpointZ*a2z

		// Raycast down along chassis negative Z axis
		rayDirX := -a2x
		rayDirY := -a2y
		rayDirZ := -a2z
		maxRayDist := w.SuspensionRestLength + w.WheelRadius + w.SuspensionMaxTravel

		hitDist, nx, ny, nz, hit := v.raycastFn(mx, my, mz, rayDirX, rayDirY, rayDirZ, maxRayDist)

		if v.throttleInput > 0 && i == 0 {
			fmt.Printf("[RAYCAST WHEEL %d] mount=(%.2f,%.2f,%.2f) dir=(%.2f,%.2f,%.2f) hitDist=%.2f hit=%v\n",
				i, mx, my, mz, rayDirX, rayDirY, rayDirZ, hitDist, hit)
		}

		if hit && hitDist > 1e-4 {
			w.InContact = true
			w.HitNormal[0] = nx
			w.HitNormal[1] = ny
			w.HitNormal[2] = nz
			w.HitPoint[0] = mx + rayDirX*hitDist
			w.HitPoint[1] = my + rayDirY*hitDist
			w.HitPoint[2] = mz + rayDirZ*hitDist

			// Compressed suspension length
			suspLen := hitDist - w.WheelRadius
			if suspLen < w.SuspensionRestLength-w.SuspensionMaxTravel {
				suspLen = w.SuspensionRestLength - w.SuspensionMaxTravel
			}
			if suspLen > w.SuspensionRestLength+w.SuspensionMaxTravel {
				suspLen = w.SuspensionRestLength + w.SuspensionMaxTravel
			}
			w.SuspensionLength = suspLen

			// Spring compression distance x > 0 when compressed
			compression := w.SuspensionRestLength - w.SuspensionLength

			// Spring velocity (positive = compressing, negative = extending)
			suspVel := (w.prevSuspensionLength - w.SuspensionLength) / dt
			w.prevSuspensionLength = w.SuspensionLength

			damping := w.SpringDampingCompression
			if suspVel < 0.0 {
				damping = w.SpringDampingRebound
			}

			// Hooke's spring force with viscous damping: F = k*x + c*v
			force := w.SpringStiffness*compression + damping*suspVel
			if force < 0.0 {
				force = 0.0
			}
			w.SuspensionForce = force

			if v.throttleInput > 0 {
				fmt.Printf("[WHEEL %d] suspLen=%.2f restLen=%.2f compression=%.3f force=%.2f InContact=%v\n",
					i, w.SuspensionLength, w.SuspensionRestLength, compression, force, w.InContact)
			}
		} else {
			w.InContact = false
			w.SuspensionLength = w.SuspensionRestLength
			w.prevSuspensionLength = w.SuspensionRestLength
			w.SuspensionForce = 0.0
			w.SkidFactor = 0.0
		}
	}

	// Apply Anti-Roll Bar coupling (left vs right per axle)
	if v.antiRollBarStiffness > 0.0 && v.wheelsLen >= 4 {
		// Front axle: wheels 0 & 1
		v.applyAntiRollPair(v.wheels[0], v.wheels[1], a2x, a2y, a2z)
		// Rear axle: wheels 2 & 3
		v.applyAntiRollPair(v.wheels[2], v.wheels[3], a2x, a2y, a2z)
	}

	// Debug: log all wheel states after suspension calculation
	if v.throttleInput > 0 {
		fmt.Printf("[WHEEL STATES] throttle=%.2f\n", v.throttleInput)
		for i := 0; i < v.wheelsLen; i++ {
			w := v.wheels[i]
			fmt.Printf("[WHEEL %d] contact=%v suspLen=%.2f comp=%.2f force=%.2f hardpoint=(%.2f,%.2f,%.2f)\n",
				i, w.InContact, w.SuspensionLength, w.SuspensionRestLength-w.SuspensionLength, w.SuspensionForce,
				w.HardpointX, w.HardpointY, w.HardpointZ)
		}
	}

	// Apply suspension normal forces to chassis
	for i := 0; i < v.wheelsLen; i++ {
		w := v.wheels[i]
		if !w.InContact || w.SuspensionForce <= 0.0 {
			continue
		}
		// Suspension pushes chassis upward along chassis vertical axis
		fx := a2x * w.SuspensionForce
		fy := a2y * w.SuspensionForce
		fz := a2z * w.SuspensionForce

		mx := cx + w.HardpointX*a0x + w.HardpointY*a1x + w.HardpointZ*a2x
		my := cy + w.HardpointX*a0y + w.HardpointY*a1y + w.HardpointZ*a2y
		mz := cz + w.HardpointX*a0z + w.HardpointY*a1z + w.HardpointZ*a2z

		v.applyWorldForceAtPoint(fx, fy, fz, mx, my, mz, cx, cy, cz)
	}

	// Compute Tire Friction (Traction, Braking, Cornering Lateral Grip)
	for i := 0; i < v.wheelsLen; i++ {
		w := v.wheels[i]
		if !w.InContact || w.SuspensionForce <= 0.0 {
			continue
		}

		// Wheel orientation considering steering angle around chassis Z (a2)
		// Positive SteeringAngle = left turn. With X forward (a0), Y left (a1), Z up (a2):
		// forward wheel direction rotates from a0 (forward) toward +a1 (left).
		cosS := math.Cos(w.SteeringAngle)
		sinS := math.Sin(w.SteeringAngle)
		// Forward wheel direction: rotate chassis forward a0 around chassis up a2
		wfX := a0x*cosS + a1x*sinS
		wfY := a0y*cosS + a1y*sinS
		wfZ := a0z*cosS + a1z*sinS
		// Lateral left wheel direction (rotates with the wheel)
		wlX := a1x*cosS - a0x*sinS
		wlY := a1y*cosS - a0y*sinS
		wlZ := a1z*cosS - a0z*sinS

		// DEBUG: print wf when it should be forward
		if v.throttleInput > 0 && i == 0 && w.SteeringAngle == 0.0 {
			fmt.Printf("[WHEEL %d] steer=0 wf=(%.3f,%.3f,%.3f) a1=(%.3f,%.3f,%.3f) wl=(%.3f,%.3f,%.3f) a0=(%.3f,%.3f,%.3f)\n",
				i, wfX, wfY, wfZ, a1x, a1y, a1z, wlX, wlY, wlZ, a0x, a0y, a0z)
		}

		// Velocity of tire contact point: V_contact = V_chassis + w x r
		rx := w.HitPoint[0] - cx
		ry := w.HitPoint[1] - cy
		rz := w.HitPoint[2] - cz
		vcx := vx + (wy*rz - wz*ry)
		vcy := vy + (wz*rx - wx*rz)
		vcz := vz + (wx*ry - wy*rx)

		// Decompose contact velocity into longitudinal and lateral speeds
		vLong := vcx*wfX + vcy*wfY + vcz*wfZ
		vLat := vcx*wlX + vcy*wlY + vcz*wlZ

		if v.throttleInput > 0 {
			fmt.Printf("[WHEEL %d] vcx=%.2f vcy=%.2f vcz=%.2f vLong=%.2f vLat=%.2f\n", i, vcx, vcy, vcz, vLong, vLat)
		}

		// Normal load on tire
		fn := w.SuspensionForce
		maxFrictionForce := fn * w.FrictionSlip

		if v.throttleInput > 0 {
			fmt.Printf("[WHEEL %d] fn=%.2f maxFrictionForce=%.2f grip=%.2f\n", i, fn, maxFrictionForce, w.FrictionSlip)
		}

		// A. Lateral force (Cornering stiffness + Pacejka-like grip saturation)
		// Tires must resist lateral sliding even when the wheel is straight.
		latForce := -vLat * w.CorneringStiffness * 50.0
		if latForce > maxFrictionForce {
			latForce = maxFrictionForce
		} else if latForce < -maxFrictionForce {
			latForce = -maxFrictionForce
		}

		if v.throttleInput > 0 {
			fmt.Printf("[WHEEL %d] steerInput=%.2f latForce=%.2f maxFrictionForce=%.2f\n", i, v.steerInput, latForce, maxFrictionForce)
		}

		// Skid factor proportional to relative side-slip
		w.SkidFactor = math.Min(1.0, math.Abs(vLat)/(math.Abs(vLong)+2.0))

		// Longitudinal force (Engine traction vs Braking)
		longForce := 0.0
		if w.Handbrake {
			// Rear locked: maximum opposing friction up to sliding limit
			longForce = -math.Copysign(math.Min(maxFrictionForce, math.Abs(vLong)*1200.0), vLong)
			w.SkidFactor = 1.0
		} else {
			// Drive traction
			if w.DriveTorque != 0.0 && w.WheelRadius > 0.0 {
				longForce += w.DriveTorque / w.WheelRadius
			}
			// Brake friction
			if w.BrakeTorque > 0.0 && w.WheelRadius > 0.0 {
				maxBrakeF := w.BrakeTorque / w.WheelRadius
				if math.Abs(vLong) > 0.05 {
					longForce -= math.Copysign(math.Min(maxBrakeF, math.Abs(vLong)*1500.0), vLong)
				}
			}
		}

		// Friction circle clamping: F_long^2 + F_lat^2 <= (mu * Fn)^2
		totalGripSq := longForce*longForce + latForce*latForce
		maxGripSq := maxFrictionForce * maxFrictionForce
		if totalGripSq > maxGripSq && totalGripSq > 1e-6 {
			scale := math.Sqrt(maxGripSq / totalGripSq)
			longForce *= scale
			latForce *= scale
			w.SkidFactor = math.Max(w.SkidFactor, 0.75)
		}

		// Combined force in world space: both traction and lateral grip act along
		// the (steered) wheel axes, so steering rotates the drive force too.
		totalFx := wfX*longForce + wlX*latForce
		totalFy := wfY*longForce + wlY*latForce
		totalFz := wfZ*longForce + wlZ*latForce

		if v.throttleInput > 0 {
			fmt.Printf("[WHEEL %d] longForce=%.2f latForce=%.2f totalFx=%.2f totalFy=%.2f totalFz=%.2f wf=(%.3f,%.3f,%.3f) wl=(%.3f,%.3f,%.3f) steer=%.2f Hardpoint=(%.2f,%.2f,%.2f)\n",
				i, longForce, latForce, totalFx, totalFy, totalFz, wfX, wfY, wfZ, wlX, wlY, wlZ, w.SteeringAngle, w.HardpointX, w.HardpointY, w.HardpointZ)
		}

		v.applyWorldForceAtPoint(totalFx, totalFy, totalFz, w.HitPoint[0], w.HitPoint[1], w.HitPoint[2], cx, cy, cz)

		// Update wheel rolling visual rotation angle
		wheelSpeed := vLong / w.WheelRadius
		if w.Handbrake {
			wheelSpeed = 0.0
		}
		w.AngularVelocity = wheelSpeed
		w.RotationAngle += wheelSpeed * dt
	}

	// Debug: log chassis state before downforce
	if v.throttleInput > 0 {
		curVx, curVy, curVz := v.entity.GetVelocity()
		avx, avy, avz := v.entity.GetAngularVelocity()
		fmt.Printf("[CHASSIS END] vel=(%.2f,%.2f,%.2f) angVel=(%.2f,%.2f,%.2f)\n", curVx, curVy, curVz, avx, avy, avz)
	}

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
func (v *RaycastVehicle) applyAntiRollPair(wL, wR *Wheel, upX, upY, upZ float64) {
	if !wL.InContact && !wR.InContact {
		return
	}
	travelL := 1.0
	if wL.InContact {
		travelL = (wL.SuspensionLength - (wL.SuspensionRestLength - wL.SuspensionMaxTravel)) / (2.0 * wL.SuspensionMaxTravel)
	}
	travelR := 1.0
	if wR.InContact {
		travelR = (wR.SuspensionLength - (wR.SuspensionRestLength - wR.SuspensionMaxTravel)) / (2.0 * wR.SuspensionMaxTravel)
	}

	diff := travelL - travelR
	antiRollForce := diff * v.antiRollBarStiffness
	if wL.InContact {
		wL.SuspensionForce -= antiRollForce
		if wL.SuspensionForce < 0.0 {
			wL.SuspensionForce = 0.0
		}
	}
	if wR.InContact {
		wR.SuspensionForce += antiRollForce
		if wR.SuspensionForce < 0.0 {
			wR.SuspensionForce = 0.0
		}
	}
}

// applyWorldForceAtPoint applies a 3D force (fx, fy, fz) at world point (px, py, pz) to the vehicle chassis.
// The force is accumulated by the cinematic entity and integrated during its Update step.
func (v *RaycastVehicle) applyWorldForceAtPoint(fx, fy, fz, px, py, pz, cx, cy, cz float64) {
	ent := v.entity
	if ent.GetMass() <= 0.0 {
		return
	}

	if v.throttleInput > 0 {
		fmt.Printf("Throttle input: %f, fx: %f, fy: %f, fz: %f\n", v.throttleInput, fx, fy, fz)
	}

	// Accumulate force and torque via the cinematic entity's force buffer.
	// Entity.AddForceAtPoint internally computes the lever arm from the entity's center of mass.
	ent.AddForceAtPoint(fx, fy, fz, px, py, pz)
}
