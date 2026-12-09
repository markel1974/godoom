package vehicle

import (
	"fmt"
	"math"
)

// maxDropDist is the maximum distance a wheel may drop when not supported by suspension contact.
const maxDropDist = 500.0

// minCompression is the minimum suspension compression distance maintained for target hit distance calculations.
const minCompression = 0.2

// Wheel models a raycast vehicle wheel with suspension, tire forces, braking, steering, and drive behavior.
type Wheel struct {
	idx       int
	raycastFn RaycastFn
	// Local hardpoint on chassis
	hardpointX, hardpointY, hardpointZ float64

	// Suspension parameters
	suspensionRestLength     float64 // Uncompressed spring length
	suspensionMaxTravel      float64 // Maximum spring compression/droop
	suspensionPrevLength     float64 // Internal state tracking
	springStiffness          float64 // Hooke's spring constant k (N/m)
	springDampingCompression float64 // Damper coefficient in compression (N*s/m)
	springDampingRebound     float64 // Damper coefficient in rebound (N*s/m)
	radius                   float64 // Outer tire radius
	width                    float64 // Tire tread width

	// Tire friction & cornering properties
	frictionSlip       float64 // Coulomb friction coefficient (mu)
	corneringStiffness float64 // Cornering grip curve slope

	// Mechanical roles
	isFront     bool // Located on front axle
	isSteerable bool // Steers with wheel input
	isDrive     bool // Powered by engine

	// Dynamic inputs
	steeringAngle float64 // Current steer angle in radians
	driveTorque   float64 // Drive torque in N*m
	brakeTorque   float64 // Braking torque in N*m
	handbrake     bool    // handbrake lock

	// Instantaneous state computed during simulation
	inContact        bool       // Is tire contacting ground?
	hitPoint         [3]float64 // World contact point
	hitNormal        [3]float64 // Ground normal at contact point
	suspensionLength float64    // Current spring length
	suspensionForce  float64    // Upward spring force (N)
	rotationAngle    float64    // Cumulative rolling angle for visual rendering (rad)
	angularVelocity  float64    // Angular wheel spin speed (rad/s)
	skidFactor       float64    // Lateral skid intensity [0..1] for tire smoke / skidmarks

	vLong     float64
	vLat      float64
	latForce  float64
	longForce float64
}

// NewWheel creates a wheel with the given raycast function, mount position, suspension, tire, and role settings.
func NewWheel(idx int, raycastFn RaycastFn, hx, hy, hz float64, radius, restLength, maxTravel float64, stiffness, dampingComp, dampingReb float64, frictionSlip, corneringStiffness float64, isFront, isSteerable, isDrive bool) *Wheel {
	w := &Wheel{
		idx:                      idx,
		raycastFn:                raycastFn,
		hardpointX:               hx,
		hardpointY:               hy,
		hardpointZ:               hz,
		radius:                   radius,
		width:                    radius * 0.5,
		suspensionRestLength:     restLength,
		suspensionMaxTravel:      maxTravel,
		suspensionLength:         restLength,
		suspensionPrevLength:     restLength,
		springStiffness:          stiffness,
		springDampingCompression: dampingComp,
		springDampingRebound:     dampingReb,
		frictionSlip:             frictionSlip,
		corneringStiffness:       corneringStiffness,
		isFront:                  isFront,
		isSteerable:              isSteerable,
		isDrive:                  isDrive,
	}
	return w
}

// GetHardpoint returns the wheel hardpoint coordinates in local chassis space.
func (w *Wheel) GetHardpoint() (float64, float64, float64) {
	return w.hardpointX, w.hardpointY, w.hardpointZ
}

// GetTargetHitDist returns the ray hit distance that leaves the suspension at minimum compression.
func (w *Wheel) GetTargetHitDist() float64 {
	// We want compression >= minCompression: restLen - (hitDist - wheelRadius) >= minCompression.
	targetHitDist := w.suspensionRestLength + w.radius - minCompression
	return targetHitDist
}

// GetMaxDropDist returns the maximum downward raycast distance used when placing the wheel.
func (w *Wheel) GetMaxDropDist() float64 {
	return maxDropDist
}

// GetMaxRayDist returns the maximum wheel raycast distance including rest length, radius, and suspension travel.
func (w *Wheel) GetMaxRayDist() float64 {
	return w.suspensionRestLength + w.radius + w.suspensionMaxTravel
}

// IsDrive reports whether the wheel receives drive torque.
func (w *Wheel) IsDrive() bool {
	return w.isDrive
}

// IsSteerable reports whether the wheel can be steered.
func (w *Wheel) IsSteerable() bool {
	return w.isSteerable
}

// IsFront reports whether the wheel is on the front axle.
func (w *Wheel) IsFront() bool {
	return w.isFront
}

// GetSteeringAngle returns the wheel's current steering angle.
func (w *Wheel) GetSteeringAngle() float64 {
	return w.steeringAngle
}

// GetBrakeBias returns the braking torque fraction for this wheel based on whether it is front or rear.
func (w *Wheel) GetBrakeBias() float64 {
	//TODO FROM CONFIG
	brakeBias := 0.60
	if !w.isFront {
		brakeBias = 0.40
	}
	return brakeBias
}

// SetBrake applies brake input scaled by maximum torque and brake bias, and engages the handbrake on rear wheels.
func (w *Wheel) SetBrake(brakeInput, maxBrakeTorque float64, handbrakeInput bool) {
	brakeBias := w.GetBrakeBias()
	w.brakeTorque = brakeInput * maxBrakeTorque * brakeBias
	w.handbrake = handbrakeInput && !w.isFront
}

// SetSteeringAngle sets the wheel steering angle, or resets it to zero when the wheel is not steerable.
func (w *Wheel) SetSteeringAngle(angle float64) {
	if w.isSteerable {
		w.steeringAngle = angle
	} else {
		w.steeringAngle = 0.0
	}
}

// SetDriveTorque sets the wheel's drive torque when it is a drive wheel, or clears it otherwise.
func (w *Wheel) SetDriveTorque(torquePerWheel float64) {
	if w.isDrive {
		w.driveTorque = torquePerWheel
	} else {
		w.driveTorque = 0.0
	}
}

// ComputeSpringCompression updates contact state, suspension length, and spring force using a chassis-space raycast.
func (w *Wheel) ComputeSpringCompression(dt, cx, cy, cz, a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z float64) {
	hpx, hpy, hpz := w.GetHardpoint()
	// Mount point in world space
	mx := cx + hpx*a0x + hpy*a1x + hpz*a2x
	my := cy + hpx*a0y + hpy*a1y + hpz*a2y
	mz := cz + hpx*a0z + hpy*a1z + hpz*a2z
	// Raycast down along chassis negative Z axis
	rayDirX := -a2x
	rayDirY := -a2y
	rayDirZ := -a2z
	maxRayDist := w.GetMaxRayDist()
	hitDist, nx, ny, nz, hit := w.raycastFn(mx, my, mz, rayDirX, rayDirY, rayDirZ, maxRayDist)

	if hit && hitDist > 1e-4 {
		w.inContact = true
		w.hitNormal[0] = nx
		w.hitNormal[1] = ny
		w.hitNormal[2] = nz
		w.hitPoint[0] = mx + rayDirX*hitDist
		w.hitPoint[1] = my + rayDirY*hitDist
		w.hitPoint[2] = mz + rayDirZ*hitDist

		// Compressed suspension length
		suspLen := hitDist - w.radius
		if suspLen < w.suspensionRestLength-w.suspensionMaxTravel {
			suspLen = w.suspensionRestLength - w.suspensionMaxTravel
		}
		if suspLen > w.suspensionRestLength+w.suspensionMaxTravel {
			suspLen = w.suspensionRestLength + w.suspensionMaxTravel
		}
		w.suspensionLength = suspLen

		// Spring compression distance x > 0 when compressed
		compression := w.suspensionRestLength - w.suspensionLength

		// Spring velocity (positive = compressing, negative = extending)
		suspVel := (w.suspensionPrevLength - w.suspensionLength) / dt
		w.suspensionPrevLength = w.suspensionLength

		damping := w.springDampingCompression
		if suspVel < 0.0 {
			damping = w.springDampingRebound
		}

		// Hooke's spring force with viscous damping: F = k*x + c*v
		force := w.springStiffness*compression + damping*suspVel
		if force < 0.0 {
			force = 0.0
		}
		w.suspensionForce = force
	} else {
		w.inContact = false
		w.suspensionLength = w.suspensionRestLength
		w.suspensionPrevLength = w.suspensionRestLength
		w.suspensionForce = 0.0
		w.skidFactor = 0.0
	}
}

// ComputeSuspensionForce returns the suspension force vector and chassis-space application point if the wheel is loaded.
func (w *Wheel) ComputeSuspensionForce(cx, cy, cz, a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z float64) (float64, float64, float64, float64, float64, float64, bool) {
	if !w.inContact || w.suspensionForce <= 0.0 {
		return 0, 0, 0, 0, 0, 0, false
	}
	// Suspension pushes chassis upward along chassis vertical axis
	fx := a2x * w.suspensionForce
	fy := a2y * w.suspensionForce
	fz := a2z * w.suspensionForce
	mx := cx + w.hardpointX*a0x + w.hardpointY*a1x + w.hardpointZ*a2x
	my := cy + w.hardpointX*a0y + w.hardpointY*a1y + w.hardpointZ*a2y
	mz := cz + w.hardpointX*a0z + w.hardpointY*a1z + w.hardpointZ*a2z
	return fx, fy, fz, mx, my, mz, true
}

// ComputeTireFriction computes tire grip forces at the contact patch from chassis motion and wheel orientation.
// It returns the world-space force, application point coordinates, and whether a valid contact force was produced.
func (w *Wheel) ComputeTireFriction(cx, cy, cz, vx, vy, vz, wx, wy, wz, a0x, a0y, a0z, a1x, a1y, a1z float64) (float64, float64, float64, float64, float64, bool) {
	if !w.inContact || w.suspensionForce <= 0.0 {
		return 0, 0, 0, 0, 0, false
	}
	// Wheel orientation considering steering angle around chassis Z (a2)
	// Positive SteeringAngle = left turn. With X forward (a0), Y left (a1), Z up (a2):
	// forward wheel direction rotates from a0 (forward) toward +a1 (left).
	cosS := math.Cos(w.steeringAngle)
	sinS := math.Sin(w.steeringAngle)

	// Forward wheel direction: rotate chassis forward a0 around chassis up a2
	wfX := a0x*cosS + a1x*sinS
	wfY := a0y*cosS + a1y*sinS
	wfZ := a0z*cosS + a1z*sinS
	// Lateral left wheel direction (rotates with the wheel)
	wlX := a1x*cosS - a0x*sinS
	wlY := a1y*cosS - a0y*sinS
	wlZ := a1z*cosS - a0z*sinS
	// Velocity of tire contact point: V_contact = V_chassis + w x r
	rx := w.hitPoint[0] - cx
	ry := w.hitPoint[1] - cy
	rz := w.hitPoint[2] - cz
	vcx := vx + (wy*rz - wz*ry)
	vcy := vy + (wz*rx - wx*rz)
	vcz := vz + (wx*ry - wy*rx)
	// Decompose contact velocity into longitudinal and lateral speeds
	w.vLong = vcx*wfX + vcy*wfY + vcz*wfZ
	w.vLat = vcx*wlX + vcy*wlY + vcz*wlZ
	// Normal load on tire
	fn := w.suspensionForce
	maxFrictionForce := fn * w.frictionSlip
	// Lateral force (Cornering stiffness + Pacejka-like grip saturation). Tires must resist lateral sliding even when the wheel is straight.
	w.latForce = -w.vLat * w.corneringStiffness * 50.0
	if w.latForce > maxFrictionForce {
		w.latForce = maxFrictionForce
	} else if w.latForce < -maxFrictionForce {
		w.latForce = -maxFrictionForce
	}
	// Skid factor proportional to relative side-slip
	w.skidFactor = math.Min(1.0, math.Abs(w.vLat)/(math.Abs(w.vLong)+2.0))
	// Longitudinal force (Engine traction vs Braking)
	w.longForce = 0.0
	if w.handbrake {
		// Rear locked: maximum opposing friction up to sliding limit
		w.longForce = -math.Copysign(math.Min(maxFrictionForce, math.Abs(w.vLong)*1200.0), w.vLong)
		w.skidFactor = 1.0
	} else {
		// Drive traction
		if w.driveTorque != 0.0 && w.radius > 0.0 {
			w.longForce += w.driveTorque / w.radius
		}
		// Brake friction or coasting rolling resistance
		if w.brakeTorque > 0.0 && w.radius > 0.0 {
			maxBrakeF := w.brakeTorque / w.radius
			if math.Abs(w.vLong) > 0.05 {
				w.longForce -= math.Copysign(math.Min(maxBrakeF, math.Abs(w.vLong)*3000.0), w.vLong)
			}
		} else if w.driveTorque == 0.0 && math.Abs(w.vLong) > 0.05 {
			w.longForce -= math.Copysign(math.Min(maxFrictionForce*0.04, math.Abs(w.vLong)*18.0), w.vLong)
		}
	}
	// Friction circle clamping: F_long^2 + F_lat^2 <= (mu * Fn)^2
	totalGripSq := w.longForce*w.longForce + w.latForce*w.latForce
	maxGripSq := maxFrictionForce * maxFrictionForce
	if totalGripSq > maxGripSq && totalGripSq > 1e-6 {
		scale := math.Sqrt(maxGripSq / totalGripSq)
		w.longForce *= scale
		w.latForce *= scale
		w.skidFactor = math.Max(w.skidFactor, 0.75)
	}
	// Combined force in world space: both traction and lateral grip act along
	// the (steered) wheel axes, so steering rotates the drive force too.
	totalFx := wfX*w.longForce + wlX*w.latForce
	totalFy := wfY*w.longForce + wlY*w.latForce
	totalFz := wfZ*w.longForce + wlZ*w.latForce

	return totalFx, totalFy, totalFz, w.hitPoint[0], w.hitPoint[1], true
}

// ComputeRollingVisualRotationAngle updates the wheel's visual rolling angle and angular velocity from longitudinal speed.
// It stops visual rolling while the handbrake is engaged and advances the angle by dt.
func (w *Wheel) ComputeRollingVisualRotationAngle(dt float64) {
	// Update wheel rolling visual rotation angle
	wheelSpeed := w.vLong / w.radius
	if w.handbrake {
		wheelSpeed = 0.0
	}
	w.angularVelocity = wheelSpeed
	w.rotationAngle += wheelSpeed * dt
}

// DebugSpringCompression prints the wheel's contact, suspension compression, force, and hardpoint diagnostics.
func (w *Wheel) DebugSpringCompression() {
	fmt.Printf("[WHEEL %d] contact=%v suspLen=%.2f comp=%.2f force=%.2f hardpoint=(%.2f,%.2f,%.2f)\n", w.idx, w.inContact, w.suspensionLength, w.suspensionRestLength-w.suspensionLength, w.suspensionForce, w.hardpointX, w.hardpointY, w.hardpointZ)
}

// DebugSteeringAngle prints steering angle, contact state, tire velocities, and tire forces for debugging.
func (w *Wheel) DebugSteeringAngle() {
	if !w.isSteerable {
		return
	}
	fmt.Printf("[WHEEL %d] contact=%v angle=%.3f  vLong=%.3f vLat=%.3f latForce=%.2f longForce=%.2f suspensionLength=%.2f suspensionForce=%.2f\n ", w.idx, w.inContact, w.steeringAngle, w.vLong, w.vLat, w.latForce, w.longForce, w.suspensionLength, w.suspensionForce)
}
