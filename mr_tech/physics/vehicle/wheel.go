package vehicle

import (
	"math"
)

// maxDropDist is the maximum distance a wheel may drop when no ground contact is found.
const maxDropDist = 500.0

// minCompression is the minimum suspension compression maintained when computing the target wheel hit distance.
const minCompression = 0.2

// PacejkaMagicFormula evaluates the normalized Pacejka magic formula for x using shape parameters b, c, and e.
func PacejkaMagicFormula(x, b, c, e float64) float64 {
	bx := b * x
	return math.Sin(c * math.Atan(bx-e*(bx-math.Atan(bx))))
}

// StabilizeLateralForce applies a solver-level Nyquist cap at low longitudinal speed
// to prevent single-frame vLat sign-reversal independently of the Pacejka tire curve.
func StabilizeLateralForce(dt, vLong, vLat, targetLatForce float64) float64 {
	if dt <= 0.0 {
		return targetLatForce
	}
	maxNyquistLat := 12000.0 * math.Abs(vLat)
	if math.Abs(vLong) < 4.0 {
		blend := 0.0
		if math.Abs(vLong) > 1.5 {
			blend = (math.Abs(vLong) - 1.5) / 2.5
		}
		maxNyquistLat = (4500.0 + blend*7500.0) * math.Abs(vLat)
	}
	if math.Abs(targetLatForce) > maxNyquistLat {
		return math.Copysign(maxNyquistLat, targetLatForce)
	}
	return targetLatForce
}

// Wheel models a vehicle wheel that combines tire contact, suspension response, and drive or brake dynamics.
type Wheel struct {
	idx       int
	raycastFn RaycastFn
	// Local hardpoint on chassis
	hardpointX, hardpointY, hardpointZ float64

	// Suspension parameters
	radius float64 // Outer tire radius
	width  float64 // Tire tread width

	// Tire friction & Pacejka Magic Formula parameters
	frictionSlip        float64 // Base Coulomb friction coefficient (mu0)
	corneringStiffness  float64 // Cornering grip slope
	inertia             float64 // Rotational moment of inertia (kg*m^2)
	bLong, cLong, eLong float64 // Pacejka longitudinal B, C, E
	bLat, cLat, eLat    float64 // Pacejka lateral B, C, E
	loadSensitivity     float64 // Vertical load sensitivity attenuation factor
	referenceLoad       float64 // Reference normal load Fn0 (N)
	relaxationLength    float64 // Tire transient relaxation length (m / world units)

	// Mechanical roles
	axle        int
	isFront     bool // Located on front axle
	isSteerable bool // Steers with wheel input
	isDrive     bool // Powered by engine

	// Dynamic inputs
	steeringAngle float64 // Current steer angle in radians
	driveTorque   float64 // Drive torque in N*m

	// Instantaneous state computed during simulation
	inContact bool       // Is tire contacting ground?
	hitPoint  [3]float64 // World contact point
	hitNormal [3]float64 // Ground normal at contact point

	rotationAngle   float64 // Cumulative rolling angle for visual rendering (rad)
	angularVelocity float64 // Angular wheel spin speed (rad/s)
	longSlip        float64 // Longitudinal slip ratio kappa
	slipAngle       float64 // Lateral slip angle alpha (rad)
	camberAngle     float64 // Dynamic suspension camber angle (rad)
	skidFactor      float64 // Combined skid intensity [0..1] for tire smoke / skidmarks

	vLong         float64
	vLat          float64
	latForce      float64
	latForceState float64 // Transient lateral force state for relaxation length
	longForce     float64
	antiRollLoad  float64 // Normal-load transfer (N) from anti-roll bar coupling

	ctx        *Context
	suspension *Suspension
	brake      *Brake
}

// NewWheel creates a wheel with the given raycast callback, hardpoint, tire, suspension, and role settings.
func NewWheel(raycastFn RaycastFn, suspension *Suspension, brake *Brake, radius, frictionSlip, corneringStiffness float64, axle int, isFront, isSteerable, isDrive bool) *Wheel {
	w := &Wheel{
		idx:                -1,
		axle:               axle,
		raycastFn:          raycastFn,
		radius:             radius,
		width:              radius * 0.5,
		frictionSlip:       frictionSlip,
		corneringStiffness: corneringStiffness,
		inertia:            math.Max(0.5*22.0*radius*radius, 0.8),
		bLong:              10.0,
		cLong:              1.65,
		eLong:              0.97,
		bLat:               math.Max(corneringStiffness*0.45, 4.0),
		cLat:               1.35,
		eLat:               0.25,
		loadSensitivity:    0.08,
		referenceLoad:      4000.0,
		relaxationLength:   math.Max(radius*0.6, 0.20),
		isFront:            isFront,
		isSteerable:        isSteerable,
		isDrive:            isDrive,
		suspension:         suspension,
		brake:              brake,
	}
	return w
}

// Mount attaches the wheel to the provided context.
func (w *Wheel) Mount(ctx *Context, hx, hy, hz float64) {
	w.ctx = ctx
	w.hardpointX, w.hardpointY, w.hardpointZ = hx, hy, hz
}

// SetIndex sets the wheel index used to identify its position in a wheel collection.
func (w *Wheel) SetIndex(idx int) {
	w.idx = idx
}

// GetHardpoint returns the wheel hardpoint coordinates in chassis space.
func (w *Wheel) GetHardpoint() (float64, float64, float64) {
	return w.hardpointX, w.hardpointY, w.hardpointZ
}

// GetTargetHitDist returns the hit distance that preserves at least the minimum suspension compression.
func (w *Wheel) GetTargetHitDist() float64 {
	// We want compression >= minCompression: restLen - (hitDist - wheelRadius) >= minCompression.
	targetHitDist := w.suspension.GetRestLength() + w.radius - minCompression
	return targetHitDist
}

// GetAxle returns the axle associated with the wheel.
func (w *Wheel) GetAxle() int {
	return w.axle
}

// GetHitPoint0 returns the first coordinate of the wheel's contact hit point.
func (w *Wheel) GetHitPoint0() float64 {
	return w.hitPoint[0]
}

// GetHitPoint1 returns the Y coordinate of the wheel's current hit point.
func (w *Wheel) GetHitPoint1() float64 {
	return w.hitPoint[1]
}

// GetHitPoint2 returns the third coordinate of the wheel contact hit point.
func (w *Wheel) GetHitPoint2() float64 {
	return w.hitPoint[2]
}

// GetMaxDropDist returns the maximum downward distance used when raycasting to place the wheel.
func (w *Wheel) GetMaxDropDist() float64 {
	return maxDropDist
}

// GetAngularVelocity returns the wheel's current angular velocity.
func (w *Wheel) GetAngularVelocity() float64 {
	return w.angularVelocity
}

// GetRadius returns the wheel radius.
func (w *Wheel) GetRadius() float64 {
	return w.radius
}

// GetHardPointY returns the wheel hardpoint's local Y coordinate.
func (w *Wheel) GetHardPointY() float64 {
	return w.hardpointY
}

// GetMaxRayDist returns the maximum raycast distance including suspension rest length, wheel radius, and max travel.
func (w *Wheel) GetMaxRayDist() float64 {
	return w.suspension.GetRestLength() + w.radius + w.suspension.GetMaxTravel()
}

// IsDrive reports whether the wheel receives drive torque.
func (w *Wheel) IsDrive() bool {
	return w.isDrive
}

// IsSteerable reports whether the wheel can be controlled by steering input.
func (w *Wheel) IsSteerable() bool {
	return w.isSteerable
}

// IsFront reports whether the wheel belongs to the front axle.
func (w *Wheel) IsFront() bool {
	return w.isFront
}

// GetSteeringAngle returns the wheel's current steering angle.
func (w *Wheel) GetSteeringAngle() float64 {
	return w.steeringAngle
}

// GetLongSlip returns the wheel's longitudinal slip.
func (w *Wheel) GetLongSlip() float64 {
	return w.longSlip
}

// GetSlipAngle returns the wheel's current slip angle.
func (w *Wheel) GetSlipAngle() float64 {
	return w.slipAngle
}

// GetCamberAngle returns the wheel's current camber angle.
func (w *Wheel) GetCamberAngle() float64 {
	return w.camberAngle
}

// GetBrakeBias returns the brake torque distribution factor for the wheel.
func (w *Wheel) GetBrakeBias() float64 {
	return w.brake.GetBrakeBias()
}

// GetBrake returns the wheel's Brake controller.
func (w *Wheel) GetBrake() *Brake {
	return w.brake
}

// GetAntiPitchForce returns the vertical (+a2) geometric suspension-link reaction force
// that counteracts longitudinal tire pitch torque according to the suspension anti-squat/anti-dive factor.
func (w *Wheel) GetAntiPitchForce(cz float64) float64 {
	if !w.inContact || w.suspension == nil || math.Abs(w.hardpointX) < 1e-4 {
		return 0.0
	}
	antiFactor := w.suspension.GetEffectiveAntiGeometry()
	if antiFactor <= 0.0 {
		return 0.0
	}
	dz := cz - w.hitPoint[2]
	return -antiFactor * w.longForce * dz / w.hardpointX
}

// GetRollCenterForce returns the vertical (+a2) geometric suspension-link reaction force
// at hardpointY that models the travel-dependent suspension roll center height ratio.
func (w *Wheel) GetRollCenterForce(cz float64) float64 {
	if !w.inContact || w.suspension == nil || math.Abs(w.hardpointY) < 1e-4 {
		return 0.0
	}
	rcRatio := w.suspension.GetEffectiveRollCenterRatio()
	if rcRatio <= 0.0 {
		return 0.0
	}
	dz := cz - w.hitPoint[2]
	return -rcRatio * w.latForce * dz / w.hardpointY
}

// GetNormalLoad returns the non-negative effective normal load (suspension + anti-roll transfer) when in contact.
func (w *Wheel) GetNormalLoad() float64 {
	if !w.inContact {
		return 0.0
	}
	f := w.suspension.GetForce() + w.antiRollLoad
	if f < 0.0 {
		return 0.0
	}
	return f
}

// SetBrake applies brake input scaled by maximum torque and wheel brake bias.
// It enables the handbrake only when requested on non-front wheels.
func (w *Wheel) SetBrake(brakeInput float64, handbrakeInput bool) {
	w.brake.Compute(brakeInput, handbrakeInput)
}

// SetSteeringAngle sets the wheel steering angle, or resets it to zero if the wheel is not steerable.
func (w *Wheel) SetSteeringAngle(steeringAngle, wheelbase, halfWidth float64) {
	if w.isSteerable {
		w.steeringAngle = w.ComputeAckermannAngle(steeringAngle, wheelbase, halfWidth)
	} else {
		w.steeringAngle = 0.0
	}
}

// SetDriveTorque sets the wheel's drive torque, or clears it when the wheel is not driven.
func (w *Wheel) SetDriveTorque(torquePerWheel float64) {
	if w.isDrive {
		w.driveTorque = torquePerWheel
	} else {
		w.driveTorque = 0.0
	}
}

// SetAntiRollLoad sets the anti-roll bar normal-load transfer (N) for the current frame.
func (w *Wheel) SetAntiRollLoad(load float64) {
	w.antiRollLoad = load
}

// ComputeSpringCompression raycasts from the wheel hardpoint and updates contact, suspension compression, and camber.
func (w *Wheel) ComputeSpringCompression() {
	w.antiRollLoad = 0.0
	hpx, hpy, hpz := w.GetHardpoint()
	a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z := w.ctx.GetAxes()
	cx, cy, cz := w.ctx.GetCenter()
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

		dt := w.ctx.GetDt()
		// Compressed suspension length
		suspLen := hitDist - w.radius

		w.suspension.Compute(dt, suspLen)
		// Dynamic negative camber gain under compression
		camberSign := 1.0
		if w.hardpointY < 0.0 {
			camberSign = -1.0
		}
		w.camberAngle = camberSign * w.suspension.ComputeCamber()
	} else {
		w.inContact = false
		w.suspension.Reset()
		w.skidFactor = 0.0
		w.longSlip = 0.0
		w.slipAngle = 0.0
		w.camberAngle = 0.0
		w.latForceState = 0.0
	}
}

// ComputeSuspensionForce returns the suspension force and hardpoint position when the wheel is in contact.
func (w *Wheel) ComputeSuspensionForce() (float64, float64, float64, float64, float64, float64, bool) {
	suspensionForce := w.suspension.GetForce()
	if !w.inContact || suspensionForce <= 0.0 {
		return 0, 0, 0, 0, 0, 0, false
	}
	a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z := w.ctx.GetAxes()
	cx, cy, cz := w.ctx.GetCenter()
	// Project suspension force along the terrain contact normal when valid.
	dirX, dirY, dirZ := a2x, a2y, a2z
	scale := 1.0
	nx, ny, nz := w.hitNormal[0], w.hitNormal[1], w.hitNormal[2]
	if nx*nx+ny*ny+nz*nz > 1e-6 {
		nDot := a2x*nx + a2y*ny + a2z*nz
		if nDot > 0.0 {
			dirX, dirY, dirZ = nx, ny, nz
			scale = nDot
		}
	}
	fx := dirX * suspensionForce * scale
	fy := dirY * suspensionForce * scale
	fz := dirZ * suspensionForce * scale
	mx := cx + w.hardpointX*a0x + w.hardpointY*a1x + w.hardpointZ*a2x
	my := cy + w.hardpointX*a0y + w.hardpointY*a1y + w.hardpointZ*a2y
	mz := cz + w.hardpointX*a0z + w.hardpointY*a1z + w.hardpointZ*a2z
	return fx, fy, fz, mx, my, mz, true
}

// ComputeTireFriction computes tire contact friction from chassis motion, wheel state, and suspension load.
// It updates wheel slip, angular velocity, and force state, returning no force when the wheel lacks valid contact.
func (w *Wheel) ComputeTireFriction() (float64, float64, float64, float64, float64, bool) {
	suspensionForce := w.suspension.GetForce()
	dt := w.ctx.GetDt()
	if !w.inContact || suspensionForce <= 0.0 {
		// Airborne wheel spin integration under engine/brake torque
		if w.brake.IsHandbrakeEngaged() {
			w.angularVelocity = 0.0
		} else if dt > 0.0 && w.inertia > 0.0 {
			netT := w.driveTorque
			brakeTorque := w.brake.Modulate(0.0, 0.0, 0.0, w.referenceLoad)
			if brakeTorque > 0.0 {
				if math.Abs(w.angularVelocity) > 0.2 {
					netT -= math.Copysign(brakeTorque, w.angularVelocity)
				} else {
					w.angularVelocity = 0.0
					netT = 0.0
				}
			}
			w.angularVelocity += (netT / w.inertia) * dt
		}
		return 0, 0, 0, 0, 0, false
	}
	// Wheel orientation considering steering angle around chassis Z (a2)
	cosS := math.Cos(w.steeringAngle)
	sinS := math.Sin(w.steeringAngle)

	a0x, a0y, a0z, a1x, a1y, a1z, _, _, _ := w.ctx.GetAxes()
	cx, cy, cz := w.ctx.GetCenter()
	vx, vy, vz := w.ctx.GetVelocity()
	wx, wy, wz := w.ctx.GetAngularVelocity()

	// Forward wheel direction: rotate chassis forward a0 around chassis up a2
	wfX := a0x*cosS + a1x*sinS
	wfY := a0y*cosS + a1y*sinS
	wfZ := a0z*cosS + a1z*sinS
	// Lateral left wheel direction (rotates with the wheel)
	wlX := a1x*cosS - a0x*sinS
	wlY := a1y*cosS - a0y*sinS
	wlZ := a1z*cosS - a0z*sinS

	// Orthonormal ground-contact basis from contact normal n:
	// project steered wheel forward onto terrain tangent plane, then wl = n x wf (left).
	nx, ny, nz := w.hitNormal[0], w.hitNormal[1], w.hitNormal[2]
	if nLenSq := nx*nx + ny*ny + nz*nz; nLenSq > 1e-6 {
		invN := 1.0 / math.Sqrt(nLenSq)
		nx *= invN
		ny *= invN
		nz *= invN

		dotFn := wfX*nx + wfY*ny + wfZ*nz
		wfX -= nx * dotFn
		wfY -= ny * dotFn
		wfZ -= nz * dotFn
		if lenF := math.Sqrt(wfX*wfX + wfY*wfY + wfZ*wfZ); lenF > 1e-6 {
			invF := 1.0 / lenF
			wfX *= invF
			wfY *= invF
			wfZ *= invF
		}

		// Right-handed cross product n x wf gives lateral left unit vector on the slope.
		wlX = ny*wfZ - nz*wfY
		wlY = nz*wfX - nx*wfZ
		wlZ = nx*wfY - ny*wfX
	}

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

	// Normal load on tire (suspension + anti-roll load transfer) with vertical load sensitivity:
	// doubling Fn yields < 2x peak grip.
	fn := math.Max(0.0, suspensionForce+w.antiRollLoad)
	muEff := w.frictionSlip / (1.0 + w.loadSensitivity*(fn/math.Max(w.referenceLoad, 1.0)))
	maxFrictionForce := fn * muEff
	camberGrip := 1.0 - 0.12*math.Abs(w.camberAngle)

	// Rotational wheel inertia sub-stepping + longitudinal slip ratio kappa
	w.longForce = 0.0
	w.longSlip = 0.0
	if w.brake.IsHandbrakeEngaged() {
		w.angularVelocity = 0.0
		w.longForce = -math.Copysign(math.Min(maxFrictionForce, math.Abs(w.vLong)*1200.0), w.vLong)
		w.longSlip = -math.Copysign(1.0, w.vLong)
		w.skidFactor = 1.0
	} else {
		// Unified rotational wheel dynamics with semi-implicit tire-slip stiffness:
		// I_w * d(omega)/dt = T_drive - T_brake - T_roll - F_long * R
		const subSteps = 8
		subDt := dt / float64(subSteps)
		denom := math.Max(math.Abs(w.vLong), 2.5)
		rollingTorque := 0.0
		if w.driveTorque == 0.0 && math.Abs(w.vLong) > 0.05 {
			rollF := math.Min(fn*0.03, math.Abs(w.vLong)*18.0)
			rollingTorque = math.Copysign(rollF*w.radius, w.vLong)
		}

		omegaZero := 0.0
		if w.radius > 1e-4 {
			omegaZero = w.vLong / w.radius
		}
		slipOmega := w.angularVelocity - omegaZero
		if w.driveTorque == 0.0 {
			// When off-throttle, residual drive slip in the direction of motion must not keep
			// propelling the vehicle forward or in reverse on subsequent frames.
			if (w.vLong >= 0.0 && slipOmega > 0.0) || (w.vLong < 0.0 && slipOmega < 0.0) {
				slipOmega = 0.0
			}
		}

		var avgLongF, lastKappa float64
		for range subSteps {
			vWheel := (omegaZero + slipOmega) * w.radius
			kappa := (vWheel - w.vLong) / denom
			if kappa > 3.0 {
				kappa = 3.0
			} else if kappa < -3.0 {
				kappa = -3.0
			}

			fLong := maxFrictionForce * PacejkaMagicFormula(kappa, w.bLong, w.cLong, w.eLong)

			if subDt > 0.0 && w.inertia > 0.0 {
				curOmega := omegaZero + slipOmega
				netTorque := w.driveTorque - fLong*w.radius - rollingTorque
				brakeTorque := w.brake.Modulate(kappa, w.vLong, fn, w.referenceLoad)
				if brakeTorque > 0.0 {
					if math.Abs(curOmega) > 0.2 {
						netTorque -= math.Copysign(brakeTorque, curOmega)
					} else if math.Abs(w.vLong) > 0.05 {
						netTorque -= math.Copysign(brakeTorque, w.vLong)
					} else {
						slipOmega = -omegaZero
						netTorque = 0.0
					}
				}
				// Semi-implicit integration of slipOmega around omegaZero using Pacejka stiffness:
				// tracks vehicle speed without lagging behind vLong/R and avoids artificial spin clamps.
				var dFdKappa float64
				if math.Abs(kappa) > 1e-4 {
					dFdKappa = math.Abs(fLong / kappa)
				} else {
					dFdKappa = maxFrictionForce * w.bLong * w.cLong
				}
				kOmega := math.Max(0.0, dFdKappa*(w.radius/denom))
				baseInertia := w.inertia
				if w.isDrive && w.driveTorque != 0.0 {
					baseInertia += w.inertia * 8.0
				}
				effInertia := baseInertia + kOmega*w.radius*subDt

				prevAngVel := omegaZero + slipOmega
				slipOmega += (netTorque / effInertia) * subDt
				nextAngVel := omegaZero + slipOmega
				if brakeTorque > 0.0 && prevAngVel*nextAngVel < 0.0 {
					slipOmega = -omegaZero
				}

				// Evaluate longitudinal force at updated wheel angular velocity
				vWheelUpdated := (omegaZero + slipOmega) * w.radius
				kappa = (vWheelUpdated - w.vLong) / denom
				if kappa > 3.0 {
					kappa = 3.0
				} else if kappa < -3.0 {
					kappa = -3.0
				}
				fLong = maxFrictionForce * PacejkaMagicFormula(kappa, w.bLong, w.cLong, w.eLong)
			}

			lastKappa = kappa
			avgLongF += fLong
		}
		w.angularVelocity = omegaZero + slipOmega
		w.longForce = avgLongF / float64(subSteps)
		w.longSlip = lastKappa
		// Solver Nyquist stability guard: passive tire slip force cannot reverse quarter-car momentum
		// in a single frame dt (prevents exponential oscillation on high-Grip / GForce=490 configs).
		if dt > 0.0 && w.radius > 1e-4 {
			slipVel := math.Abs(w.angularVelocity*w.radius - w.vLong)
			driveF := math.Abs(w.driveTorque) / w.radius
			brakeF := w.brake.GetEffectiveBrakeTorque() / w.radius
			maxNyquistLong := (375.0*slipVel)/dt + driveF + brakeF
			if math.Abs(w.longForce) > maxNyquistLong {
				w.longForce = math.Copysign(maxNyquistLong, w.longForce)
			}
		}
	}

	// Lateral force via Pacejka Magic Formula (B, C, D, E):
	// Cornering stiffness is calibrated to vertical load (independent of longitudinal speed),
	// attenuated by longitudinal slip usage (combined slip), and filtered via relaxation length.
	effLong := math.Max(math.Abs(w.vLong), 2.0)
	w.slipAngle = math.Atan2(w.vLat, effLong)
	loadNorm := fn / math.Max(w.referenceLoad, 1.0)
	if loadNorm > 2.5 {
		loadNorm = 2.5
	}
	cAlpha := w.corneringStiffness * 450.0 * math.Max(loadNorm, 0.25) * math.Sqrt(math.Max(w.frictionSlip, 1.0))
	longUsage := math.Min(0.65, math.Abs(w.longSlip)*0.45)
	latCapacity := maxFrictionForce * camberGrip * math.Sqrt(math.Max(0.25, 1.0-longUsage*longUsage))
	if w.brake.IsHandbrakeEngaged() {
		latCapacity *= 0.25 // Locked wheel loses lateral cornering grip
	}
	bLat := w.bLat
	if latCapacity > 1e-6 && w.cLat > 1e-6 {
		bLat = cAlpha / (w.cLat * latCapacity)
	}
	targetLatForce := -latCapacity * PacejkaMagicFormula(w.slipAngle, bLat, w.cLat, w.eLat)
	targetLatForce = StabilizeLateralForce(dt, w.vLong, w.vLat, targetLatForce)
	relaxAlpha := 1.0
	if dt > 0.0 && w.relaxationLength > 1e-4 {
		rollDist := math.Max(math.Abs(w.vLong), 1.0) * dt
		relaxAlpha = math.Min(1.0, rollDist/w.relaxationLength+25.0*dt)
	}
	w.latForceState += relaxAlpha * (targetLatForce - w.latForceState)
	w.latForce = w.latForceState

	if !w.brake.IsHandbrakeEngaged() {
		latSkid := math.Min(1.0, math.Abs(w.vLat)/(math.Abs(w.vLong)+2.0))
		longSkid := math.Min(1.0, math.Abs(w.longSlip)/0.35)
		w.skidFactor = math.Max(latSkid, longSkid)
	}

	// Combined slip friction ellipse: F_long^2 + F_lat^2 <= (mu_eff * Fn)^2
	totalGripSq := w.longForce*w.longForce + w.latForce*w.latForce
	maxGripSq := maxFrictionForce * maxFrictionForce
	if totalGripSq > maxGripSq && totalGripSq > 1e-6 {
		scale := math.Sqrt(maxGripSq / totalGripSq)
		w.longForce *= scale
		w.latForce *= scale
		w.skidFactor = math.Max(w.skidFactor, 0.75)
	}
	// Combined force in world space along tangent-projected wheel axes
	totalFx := wfX*w.longForce + wlX*w.latForce
	totalFy := wfY*w.longForce + wlY*w.latForce
	totalFz := wfZ*w.longForce + wlZ*w.latForce

	return totalFx, totalFy, totalFz, w.hitPoint[0], w.hitPoint[1], true
}

// ComputeRollingVisualRotationAngle updates the wheel's visual rotation angle over dt.
// It stops angular velocity first when the handbrake is engaged.
func (w *Wheel) ComputeRollingVisualRotationAngle(dt float64) {
	if w.brake.IsHandbrakeEngaged() {
		w.angularVelocity = 0.0
	}
	w.rotationAngle += w.angularVelocity * dt
}

// ComputeAckermannAngle calculates inner/outer wheel steering angles from wheelbase and half-track width.
func (w *Wheel) ComputeAckermannAngle(baseAngle, wheelbase, halfWidth float64) float64 {
	absAngle := math.Abs(baseAngle)
	if absAngle <= 1e-5 || wheelbase <= 1e-4 || halfWidth <= 1e-4 {
		return baseAngle
	}
	hardpointY := w.hardpointY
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
