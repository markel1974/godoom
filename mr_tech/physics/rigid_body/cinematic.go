package rigid_body

import (
	"math"
)

const (
	airFriction = 0.99

	// minVelocity represents the minimum velocity threshold below which motion is considered negligible.
	minVelocity = 0.1

	floorNormalThreshold = 0.7

	defaultPenetrationSlop = 0.02

	// Tight skin slop for immutable static world walls, floors, and ceilings.
	staticPenetrationSlop = 0.001

	// Positional Gauss-Seidel relaxation factor applied per iteration during StageResolvePosition.
	posCorrectionFactor = 0.75

	defaultMaxTiltVel = 2.5

	defaultMaxYawVel = 4.5

	sleepEpsilon = 0.005

	angSleepEpsilon = 0.08

	// Continuous calm duration and motion thresholds before putting a grounded island to sleep.
	sleepTimeThreshold = 0.45

	sleepAngVelMax = angSleepEpsilon * 1.5

	sleepAngVelMaxSq = sleepAngVelMax * sleepAngVelMax

	sleepPushSlopSq = (defaultPenetrationSlop * 2.0) * (defaultPenetrationSlop * 2.0)

	wakeLinVelSq = 4.0 * 4.0

	wakeAngVelSq = 0.60 * 0.60

	rotScale = 1.0

	defaultInertia = 32.0

	// Inertia validation and computation constants (numerical guards only, to preserve light/small body scaling).
	minInertiaMass = 1e-3

	minInertiaExtent = 1.0

	minInertiaDiagRatio = 1e-4

	cuboidInertiaFactor = 1.0 / 12.0

	gyroEnergyEpsilon = 1e-12

	restitutionEpsilon = 1e-6

	tangentLenEpsilon = 1e-8

	// Exponential damping bases (per second, scaled via math.Pow(base, dt)).
	groundYawDampingBase = 0.02

	groundTiltDampingBase = 0.05

	lowEnergyTiltDampingBase = 0.004

	airAngDampingBase = 0.65

	// Upright PD stabilizer gains and thresholds (critically damped).
	uprightTiltSqThreshold = 1e-6

	uprightSleepTiltSqThreshold = 1e-5

	uprightAxisZThreshold = 0.999999

	uprightGroundStiffness = 140.0

	uprightGroundDamping = 24.0

	uprightAirStiffness = 60.0

	uprightAirDamping = 15.5

	uprightFlipLenEpsilon = 1e-6

	// Low-energy ground settling and yaw stabilization thresholds.
	lowEnergyGroundTiltSq = 2.5

	lowEnergyGroundHorizSq = 6400.0

	nearFlatFaceAlignCos = 0.99

	lowEnergyYawSpinLimit = 1.5

	// Impact restitution slop thresholds.
	restitutionSlopGravityFactor = 2.0

	minRestitutionSlop = 2.0

	groundedImpactNormalThreshold = 0.25

	// Low-energy floor friction torque attenuation thresholds.
	frictionLowEnergyHorizSq = 10000.0

	frictionLowEnergyTiltSq = 2.25

	frictionEdgeRotScale = 0.35

	// World-to-SI scale matching GForce = 9.8 * 50.0 (50 engine units per meter).
	worldUnitsPerMeter = 50.0

	invWorldUnitsSq = 1.0 / (worldUnitsPerMeter * worldUnitsPerMeter)

	// Standard gravity in world units (9.8 m/s² * 50 units/m = 490 units/s²).
	standardWorldGravity = 9.8 * worldUnitsPerMeter

	angLimitEpsilon = 1e-9
)

// GetWorldUnitsPerMeter returns the number of world/engine units per SI meter.
// This constant defines the scale conversion between physics (SI) and world space.
func GetWorldUnitsPerMeter() float64 {
	return worldUnitsPerMeter
}

// GetStandardWorldGravity returns the standard gravity acceleration in world units.
// This is 9.8 m/s² * 50 units/m = 490 units/s².
func GetStandardWorldGravity() float64 {
	return standardWorldGravity
}

// Cinematic represents the physical state and 6-DoF rigid-body dynamics of an object in a simulation.
type Cinematic struct {
	mass                   float64
	invMass                float64
	vx                     float64
	vy                     float64
	vz                     float64
	ax                     float64
	ay                     float64
	az                     float64
	wx                     float64
	wy                     float64
	wz                     float64
	torqueX                float64
	torqueY                float64
	torqueZ                float64
	vMin                   float64
	airFriction            float64
	airDamping             float64
	airAngDamping          float64
	gForce                 float64
	material               *PhysicsMaterial
	sleepThresholdSq       float64
	maxTiltVel             float64
	maxYawVel              float64
	dt                     float64
	terminalZVelocity      float64
	onGround               bool
	isTilted               bool
	keepUpright            bool
	uprightLocked          bool
	kinematic              bool
	groundYawDamping       float64
	groundTiltDamping      float64
	lowEnergyTiltDamping   float64
	calmRagdollDamping     float64
	calmSettlingDamping    float64
	calmAngSettlingDamping float64
	calmUpdateDamping      float64
	calmPushSlopSq         float64
	calmAngVelSq           float64
	supportPushSlopSq      float64
	faceAlignCos           float64
	sleeping               bool
	sleepTimer             float64
	preSolveVx             float64
	preSolveVy             float64
	preSolveVz             float64
	preSolveWx             float64
	preSolveWy             float64
	preSolveWz             float64
	hasPreSolve            bool
	r                      *Matrix3x3
	body                   *Matrix3x3 // Body-space inertia tensor.
	bodyInv                *Matrix3x3 // Body-space inverse inertia tensor.
	world                  *Matrix3x3
	worldInv               *Matrix3x3
}

// NewCinematic initializes a new Cinematic instance with specified mass, restitution, ground friction, and gravitational force.
// Mass and restitution values are clamped to ensure physical validity. Returns a pointer to the initialized Cinematic.
func NewCinematic(dt float64, mass, restitution, groundFriction float64, restCombine, frictionCombine int, gForce float64) *Cinematic {
	invMass := 0.0
	if mass <= 0.0 {
		mass = 0.0
	} else {
		invMass = 1.0 / mass
	}
	mat := NewPhysicsMaterial(restitution, groundFriction, CombineMode(restCombine), CombineMode(frictionCombine), dt)
	a := &Cinematic{
		gForce:           gForce,
		vMin:             minVelocity,
		sleepThresholdSq: minVelocity * minVelocity,
		maxTiltVel:       defaultMaxTiltVel,
		maxYawVel:        defaultMaxYawVel,
		mass:             mass,
		invMass:          invMass,
		material:         mat,
		onGround:         false,
		airFriction:      airFriction,
		keepUpright:      false,
		r:                NewMatrix3x3(),
		body:             NewMatrix3x3(),
		bodyInv:          NewMatrix3x3(),
		world:            NewMatrix3x3(),
		worldInv:         NewMatrix3x3(),
	}

	a.UpdateInertia(defaultInertia, defaultInertia, defaultInertia)
	a.SetDt(dt)
	a.SetOnGround(false)
	return a
}

// SetKeepUpright enables or disables the automatic upright PD stabilizer during Update.
func (e *Cinematic) SetKeepUpright(keepUpright bool) {
	if !keepUpright && e.uprightLocked {
		return
	}
	e.keepUpright = keepUpright
	e.SetOnGround(false)
}

// LockUpright locks upright stabilization on so billboard sprites cannot tumble on death.
func (e *Cinematic) LockUpright() {
	e.uprightLocked = true
	e.keepUpright = true
}

// IsUprightLocked reports whether upright stabilization is locked.
func (e *Cinematic) IsUprightLocked() bool {
	return e.uprightLocked
}

// KeepUpright reports whether the automatic upright PD stabilizer is enabled.
func (e *Cinematic) KeepUpright() bool {
	return e.keepUpright
}

// SetInertiaTensor sets the body-space inertia tensor from the mesh inertia tensor expressed per unit mass.
func (e *Cinematic) SetInertiaTensor(ixx, ixy, ixz, iyy, iyz, izz float64) bool {
	if e.invMass == 0.0 || e.mass <= 0.0 {
		return false
	}

	factor := math.Max(e.mass, minInertiaMass) * rotScale

	a := ixx * factor
	b := ixy * factor
	c := ixz * factor
	d := iyy * factor
	f := iyz * factor
	g := izz * factor

	// Inverse of the symmetric matrix:
	//
	// | a b c |
	// | b d f |
	// | c f g |

	c00 := d*g - f*f
	c01 := c*f - b*g
	c02 := b*f - c*d
	c11 := a*g - c*c
	c12 := b*c - a*f
	c22 := a*d - b*b

	det := a*c00 + b*c01 + c*c02

	minDiag := factor * minInertiaDiagRatio
	// Reject non-positive-definite, degenerate, or invalid inertia tensors.
	if a <= minDiag || d <= minDiag || g <= minDiag ||
		c00 <= 0.0 || c11 <= 0.0 || c22 <= 0.0 ||
		det <= 0.0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return false
	}
	invDet := 1.0 / det
	invA := c00 * invDet
	invB := c01 * invDet
	invC := c02 * invDet
	invD := c11 * invDet
	invF := c12 * invDet
	invG := c22 * invDet
	if math.IsNaN(invA) || math.IsInf(invA, 0) ||
		math.IsNaN(invB) || math.IsInf(invB, 0) ||
		math.IsNaN(invC) || math.IsInf(invC, 0) ||
		math.IsNaN(invD) || math.IsInf(invD, 0) ||
		math.IsNaN(invF) || math.IsInf(invF, 0) ||
		math.IsNaN(invG) || math.IsInf(invG, 0) {
		return false
	}
	e.body.Set(a, b, c, b, d, f, c, f, g)
	e.bodyInv.Set(invA, invB, invC, invB, invD, invF, invC, invF, invG)
	return true
}

// UpdateInertia computes the inverse principal moments of inertia for a solid cuboid of dimensions (w, h, d)
// and initializes the world-space inverse inertia tensor.
func (e *Cinematic) UpdateInertia(w, h, d float64) {
	if e.invMass == 0.0 || e.mass <= 0.0 {
		e.body.Reset()
		e.bodyInv.Reset()
		e.world.Reset()
		e.worldInv.Reset()
		return
	}
	if w < minInertiaExtent {
		w = minInertiaExtent
	}
	if h < minInertiaExtent {
		h = minInertiaExtent
	}
	if d < minInertiaExtent {
		d = minInertiaExtent
	}
	// Solid cuboid inertia per unit mass.
	e.SetInertiaTensor((h*h+d*d)*cuboidInertiaFactor, 0, 0, (w*w+d*d)*cuboidInertiaFactor, 0, (w*w+h*h)*cuboidInertiaFactor)
	// Initially identity orientation.
	e.SyncWorldInertia(1, 0, 0, 0, 1, 0, 0, 0, 1)
}

// SyncWorldInertia updates the world-space inertia and inverse inertia tensors from the local orientation axes
// expressed in world space: row 0 = local X (a00,a01,a02), row 1 = local Y (a10,a11,a12), row 2 = local Z (a20,a21,a22).
// It clears both tensors when the body has zero inverse mass.
func (e *Cinematic) SyncWorldInertia(a00, a01, a02, a10, a11, a12, a20, a21, a22 float64) {
	e.faceAlignCos = math.Max(math.Abs(a02), math.Max(math.Abs(a12), math.Abs(a22)))
	if e.invMass == 0.0 {
		e.world.Reset()
		e.worldInv.Reset()
		return
	}
	e.r.Set(a00, a01, a02, a10, a11, a12, a20, a21, a22)
	e.r.Multiply(e.world, e.worldInv, e.body, e.bodyInv)
}

// applyWorldInvInertia multiplies a world-space vector by the 3x3 world-space inverse inertia tensor I_world^-1.
func (e *Cinematic) applyWorldInvInertia(tx, ty, tz float64) (float64, float64, float64) {
	return e.worldInv.MultiplySymmetric(tx, ty, tz)
}

// SetDt configures the time step, ground friction, and air friction values for the cinematic simulation.
func (e *Cinematic) SetDt(dt float64) {
	e.dt = dt
	e.groundYawDamping = math.Pow(groundYawDampingBase, e.dt)
	e.groundTiltDamping = math.Pow(groundTiltDampingBase, e.dt)
	e.lowEnergyTiltDamping = math.Pow(lowEnergyTiltDampingBase, e.dt)
	refSteps := e.dt * 120.0
	dtScale := math.Max(1.0, math.Min(4.0, refSteps))
	e.calmRagdollDamping = math.Pow(0.78, refSteps)
	e.calmSettlingDamping = math.Pow(0.65, refSteps)
	e.calmAngSettlingDamping = math.Pow(0.65, refSteps*dtScale)
	e.calmUpdateDamping = math.Pow(0.80, refSteps)
	calmSlop := defaultPenetrationSlop * (1.0 + dtScale)
	e.calmPushSlopSq = calmSlop * calmSlop
	calmAngVel := 0.60 * dtScale
	e.calmAngVelSq = calmAngVel * calmAngVel
	supportSlop := 0.01 * dtScale
	e.supportPushSlopSq = supportSlop * supportSlop
	e.material.SetDt(e.dt)
	e.airDamping = math.Pow(e.airFriction, e.dt)
	e.airAngDamping = math.Pow(airAngDampingBase, e.dt)
	if e.airDamping >= 1.0 {
		// No atmospheric friction, terminal velocity would tend to infinity
		e.terminalZVelocity = -math.MaxFloat64
	} else {
		// Calculation of the integrator's asymptote
		e.terminalZVelocity = (-e.gForce * e.dt * e.airDamping) / (1.0 - e.airDamping)
	}
}

// SetAngularVelocityLimits configures per-entity tilt (roll/pitch) and yaw speed caps (rad/s).
func (e *Cinematic) SetAngularVelocityLimits(maxTiltVel, maxYawVel float64) {
	if maxTiltVel >= 0.0 {
		e.maxTiltVel = maxTiltVel
	}
	if maxYawVel >= 0.0 {
		e.maxYawVel = maxYawVel
	}
}

// GetAngularVelocityLimits returns this entity's configured tilt (roll/pitch) and yaw speed caps (rad/s).
func (e *Cinematic) GetAngularVelocityLimits() (float64, float64) {
	return e.maxTiltVel, e.maxYawVel
}

// Stop halts the entity's motion by setting its linear and angular velocity components to zero.
func (e *Cinematic) Stop() {
	e.ax = 0.0
	e.ay = 0.0
	e.az = 0.0
	e.vx = 0.0
	e.vy = 0.0
	e.vz = 0.0
	e.StopAngular()
}

// StopAngular halts the entity's rotational motion by zeroing angular velocity and angular acceleration.
func (e *Cinematic) StopAngular() {
	e.wx = 0.0
	e.wy = 0.0
	e.wz = 0.0
	e.torqueX = 0.0
	e.torqueY = 0.0
	e.torqueZ = 0.0
}

// GetAngularVelocity returns the current angular velocity components (wx, wy, wz) in rad/s.
func (e *Cinematic) GetAngularVelocity() (float64, float64, float64) {
	return e.wx, e.wy, e.wz
}

// SetAngularVelocity sets the angular velocity components (wx, wy, wz) in rad/s.
func (e *Cinematic) SetAngularVelocity(wx, wy, wz float64) {
	if wx != 0.0 || wy != 0.0 || wz != 0.0 {
		e.WakeUp()
	}
	e.wx = wx
	e.wy = wy
	e.wz = wz
}

// IsSleeping reports whether the body is currently asleep in the physics solver.
func (e *Cinematic) IsSleeping() bool {
	return e.sleeping
}

// WakeUp wakes the body from sleep and resets its calm accumulator timer.
func (e *Cinematic) WakeUp() {
	e.sleeping = false
	e.sleepTimer = 0.0
}

// SetSleeping sets the sleeping state; entering sleep zeroes residual velocities, accelerations, and torques.
func (e *Cinematic) SetSleeping(sleeping bool) {
	if !sleeping {
		e.WakeUp()
		return
	}
	e.sleeping = true
	e.sleepTimer = sleepTimeThreshold
	e.Stop()
}

func (e *Cinematic) scaleCalmAxes(linScale, angScale float64) {
	e.vx *= linScale
	e.vy *= linScale
	e.vz *= linScale
	e.wx *= angScale
	e.wy *= angScale
	e.wz *= angScale
}

func (e *Cinematic) scaleCalmMotion(scale float64) {
	e.scaleCalmAxes(scale, scale)
}

// DampCalmRagdoll applies gentle joint-support damping to slow 6-DoF ragdoll limbs below ~0.1 m/s
// so multi-link chains settle instead of orbiting endlessly on single corner contacts.
func (e *Cinematic) DampCalmRagdoll() {
	if e.keepUpright || e.invMass <= 0.0 {
		return
	}
	// Use horizontal velocity squared for the gate: vz can be high from gravity
	// accumulation on tilted grounded bodies even when the limb is essentially at rest.
	hSpdSq := e.vx*e.vx + e.vy*e.vy
	wSq := e.wx*e.wx + e.wy*e.wy + e.wz*e.wz
	if hSpdSq < 25.0 && wSq < 0.16 {
		e.scaleCalmMotion(e.calmRagdollDamping)
	}
}

func (e *Cinematic) effectiveVelSq(postPrepare bool) (float64, float64) {
	vz := e.vz
	if postPrepare && e.onGround && !e.keepUpright && vz < 0.0 {
		vz = math.Min(0.0, vz+e.gForce*e.dt*1.1)
	}
	vSq := e.vx*e.vx + e.vy*e.vy + vz*vz
	wSq := e.wx*e.wx + e.wy*e.wy + e.wz*e.wz
	return vSq, wSq
}

// FloorWakePenThreshold returns the resting penetration allowance above a floor support,
// scaling with one timestep of downward gravity displacement (g * dt^2).
func (e *Cinematic) FloorWakePenThreshold() float64 {
	return 0.05 + e.gForce*e.dt*e.dt
}

// HasWakeMotion reports whether this body has active motion beyond calm resting contact thresholds.
// When postPrepare is true, one frame of gravity on a grounded 6-DoF body is discounted before checking vertical speed.
func (e *Cinematic) HasWakeMotion(pushSq float64, postPrepare bool) bool {
	pushLim := sleepPushSlopSq
	if !e.keepUpright {
		pushLim = e.calmPushSlopSq
	}
	if pushSq > pushLim {
		return true
	}
	vSq, wSq := e.effectiveVelSq(postPrepare)
	return vSq > wakeLinVelSq || wSq > wakeAngVelSq
}

// HasSupportMotion reports whether body motion exceeds resting micro-noise so sleeping bodies atop it must wake.
func (e *Cinematic) HasSupportMotion(pushSq float64, postPrepare bool) bool {
	if !e.onGround || pushSq > e.supportPushSlopSq {
		return true
	}
	vSq, wSq := e.effectiveVelSq(postPrepare)
	return vSq > 0.25 || wSq > 0.04
}

// DampCalmSettling gently damps residual post-solve micro-creep and corner wobble on grounded 6-DoF bodies
// whose per-step displacement is already within resting slop so dense piles settle instead of orbiting forever.
func (e *Cinematic) DampCalmSettling(pushSq float64) {
	if e.keepUpright || e.invMass <= 0.0 || !e.onGround || pushSq > e.calmPushSlopSq {
		return
	}
	// Use horizontal velocity squared for the gate: vz can be high from gravity
	// accumulation on tilted grounded bodies even when the body is essentially at rest.
	hSpdSq := e.vx*e.vx + e.vy*e.vy
	wSq := e.wx*e.wx + e.wy*e.wy + e.wz*e.wz
	if hSpdSq < 9.0 && wSq < e.calmAngVelSq {
		e.scaleCalmAxes(e.calmSettlingDamping, e.calmAngSettlingDamping)
	}
}

// UpdateSleepState advances or resets the calm accumulator based on post-solver linear/angular speed and push-out delta.
// It returns true when the body satisfies all rest conditions for at least sleepTimeThreshold seconds.
func (e *Cinematic) UpdateSleepState(canSleep bool, pushSq float64) bool {
	return e.UpdateSleepStateWithSupport(canSleep, pushSq, false)
}

// UpdateSleepStateWithSupport behaves like UpdateSleepState, optionally treating externalSupport
// (e.g. a grounded joint-connected neighbor) as ground support without altering ground friction.
func (e *Cinematic) UpdateSleepStateWithSupport(canSleep bool, pushSq float64, externalSupport bool) bool {
	pushLim := sleepPushSlopSq
	if externalSupport || !e.keepUpright {
		pushLim = e.calmPushSlopSq
	}
	if !canSleep || e.invMass <= 0.0 || (!e.onGround && !externalSupport) || (e.keepUpright && e.isTilted) || pushSq > pushLim {
		e.sleepTimer = 0.0
		return false
	}
	if e.ax != 0.0 || e.ay != 0.0 || e.az != 0.0 || e.torqueX != 0.0 || e.torqueY != 0.0 || e.torqueZ != 0.0 {
		e.sleepTimer = 0.0
		return false
	}
	linThresh := math.Max(e.vMin*2.0, (sleepEpsilon/e.dt)*1.5)
	angMaxSq := sleepAngVelMaxSq
	if externalSupport || !e.keepUpright {
		// Free 6-DoF bodies and joint-supported ragdoll limbs can retain tiny resting creep or corner
		// micro-spin under PGS; calibrate calm speed to ~8 cm/s (4.0 units/s at 50 units/m) alongside net slop.
		if linThresh < 4.0 {
			linThresh = 4.0
		}
		if angMaxSq < 0.28*0.28 {
			angMaxSq = 0.28 * 0.28
		}
	}
	vSq := e.vx*e.vx + e.vy*e.vy + e.vz*e.vz
	wSq := e.wx*e.wx + e.wy*e.wy + e.wz*e.wz
	if vSq > linThresh*linThresh || wSq > angMaxSq {
		e.sleepTimer = 0.0
		return false
	}
	e.sleepTimer += e.dt
	return e.sleepTimer >= sleepTimeThreshold
}

// AddImpulseAtOffset applies an angular impulse Δω = I_world^-1 (r × J) generated by linear impulse (jx, jy, jz) at lever arm (rx, ry, rz).
func (e *Cinematic) AddImpulseAtOffset(jx, jy, jz, rx, ry, rz float64) {
	if e.invMass == 0.0 {
		return
	}
	if jx != 0.0 || jy != 0.0 || jz != 0.0 {
		e.WakeUp()
	}
	// Angular impulse: ΔL = r × J
	tx := ry*jz - rz*jy
	ty := rz*jx - rx*jz
	tz := rx*jy - ry*jx
	// Angular velocity variation: Δω = I_world^-1 * ΔL
	dwx, dwy, dwz := e.applyWorldInvInertia(tx, ty, tz)
	e.wx = math.Max(-e.maxTiltVel, math.Min(e.maxTiltVel, e.wx+dwx))
	e.wy = math.Max(-e.maxTiltVel, math.Min(e.maxTiltVel, e.wy+dwy))
	e.wz = math.Max(-e.maxYawVel, math.Min(e.maxYawVel, e.wz+dwz))
}

// IsRotating reports whether the object has any non-zero angular velocity.
func (e *Cinematic) IsRotating() bool {
	return e.wx != 0.0 || e.wy != 0.0 || e.wz != 0.0
}

// IsTilted reports whether the cinematic is tilted.
func (e *Cinematic) IsTilted() bool {
	return e.isTilted
}

// SetKinematic toggles kinematic mode where the body acts as a zero-invMass moving collider without accumulating external forces.
func (e *Cinematic) SetKinematic(kinematic bool) {
	e.kinematic = kinematic
}

// IsKinematic reports whether this body is driven kinematically.
func (e *Cinematic) IsKinematic() bool {
	return e.kinematic
}

// SetOnGround sets the entity's ground state and adjusts vertical velocity for upright grounded bodies.
func (e *Cinematic) SetOnGround(onGround bool) {
	e.onGround = onGround
	if e.onGround && e.keepUpright && e.vz < 0.0 {
		e.vz = 0.0
	}
}

// IsOnGround returns true if the entity is currently in contact with the ground, otherwise false.
func (e *Cinematic) IsOnGround() bool {
	return e.onGround
}

// GetVx returns the current velocity of the entity along the x-axis.
func (e *Cinematic) GetVx() float64 {
	return e.vx
}

// GetVy returns the current velocity value along the Y-axis for the Cinematic instance.
func (e *Cinematic) GetVy() float64 {
	return e.vy
}

// GetVz retrieves the current velocity along the Z-axis of the Cinematic entity.
func (e *Cinematic) GetVz() float64 {
	return e.vz
}

// SetVx sets the velocity along the X-axis for the Cinematic object.
func (e *Cinematic) SetVx(vx float64) {
	if vx != 0.0 {
		e.WakeUp()
	}
	e.vx = vx
}

// SetVy sets the vertical velocity (vy) of the Cinematic object to the specified value.
func (e *Cinematic) SetVy(vy float64) {
	if vy != 0.0 {
		e.WakeUp()
	}
	e.vy = vy
}

// SetVz sets the z-axis velocity (vz) for the Cinematic object.
func (e *Cinematic) SetVz(vz float64) {
	if vz != 0.0 {
		e.WakeUp()
	}
	e.vz = vz
}

// SetV sets the velocity components vx, vy, and vz for the cinematic entity.
func (e *Cinematic) SetV(vx, vy, vz float64) {
	if vx != 0.0 || vy != 0.0 || vz != 0.0 {
		e.WakeUp()
	}
	e.vx = vx
	e.vy = vy
	e.vz = vz
}

// AddV increments the velocity components (vx, vy, vz) of the Cinematic object by the specified values.
func (e *Cinematic) AddV(vx, vy, vz float64) {
	if vx != 0.0 || vy != 0.0 || vz != 0.0 {
		e.WakeUp()
	}
	e.vx += vx
	e.vy += vy
	e.vz += vz
}

// SubV subtracts the given velocity components (vx, vy, vz) from the Cinematic object's current velocity.
func (e *Cinematic) SubV(vx, vy, vz float64) {
	e.vx -= vx
	e.vy -= vy
	e.vz -= vz
}

// ClampNormalVelocity removes any velocity component directed opposite to outward surface normal (nx, ny, nz).
func (e *Cinematic) ClampNormalVelocity(nx, ny, nz float64) {
	vn := e.vx*nx + e.vy*ny + e.vz*nz
	if vn < 0.0 {
		e.vx -= vn * nx
		e.vy -= vn * ny
		e.vz -= vn * nz
	}
}

// GetDt retrieves the current delta time (dt) value for the Cinematic instance.
func (e *Cinematic) GetDt() float64 {
	return e.dt
}

// GetInvMass returns the inverse mass of the Cinematic object, which is used for physics calculations.
func (e *Cinematic) GetInvMass() float64 {
	return e.invMass
}

// GetMass returns the mass of the Cinematic object.
func (e *Cinematic) GetMass() float64 {
	return e.mass
}

// GetGForce returns the value of the gravitational force acting on the Cinematic entity.
func (e *Cinematic) GetGForce() float64 {
	return e.gForce
}

// GetVelocity returns the current velocity components (vx, vy, vz) of the cinematic object.
func (e *Cinematic) GetVelocity() (float64, float64, float64) {
	return e.vx, e.vy, e.vz
}

// GetV returns the current velocity components (vx, vy, vz) of the cinematic object, matching SetV.
func (e *Cinematic) GetV() (float64, float64, float64) {
	return e.vx, e.vy, e.vz
}

// GetFrameDisplacement calculates and returns the displacement in the x, y, and z directions based on velocity and time step.
func (e *Cinematic) GetFrameDisplacement() (float64, float64, float64) {
	return e.vx * e.dt, e.vy * e.dt, e.vz * e.dt
}

// IsMoving returns true if the object has any non-zero linear or angular velocity components.
func (e *Cinematic) IsMoving() bool {
	return e.vx != 0.0 || e.vy != 0.0 || e.vz != 0.0 || e.wx != 0.0 || e.wy != 0.0 || e.wz != 0.0
}

// AddForce applies a force to the object by modifying its acceleration components (ax, ay, az) using the force and inverse mass.
func (e *Cinematic) AddForce(fx, fy, fz float64) {
	if e.kinematic || e.invMass == 0.0 {
		return
	}
	if fx != 0.0 || fy != 0.0 || fz != 0.0 {
		e.WakeUp()
	}
	e.ax += fx * e.invMass
	e.ay += fy * e.invMass
	e.az += fz * e.invMass
}

// AddForceAtPoint applies a world-space force at a point and accumulates the resulting force and torque.
func (e *Cinematic) AddForceAtPoint(fx, fy, fz float64, px, py, pz float64, cx, cy, cz float64) {
	if e.kinematic || e.invMass == 0.0 {
		return
	}
	if fx != 0.0 || fy != 0.0 || fz != 0.0 {
		e.WakeUp()
	}
	// Accumulate linear acceleration.
	e.AddForce(fx, fy, fz)
	// Lever arm from center of mass to application point.
	rx := px - cx
	ry := py - cy
	rz := pz - cz
	// Torque: τ = r × F
	tx := ry*fz - rz*fy
	ty := rz*fx - rx*fz
	tz := rx*fy - ry*fx
	// Accumulate world-space torque.
	e.torqueX += tx
	e.torqueY += ty
	e.torqueZ += tz
}

// SetIsTilted sets the tilted state of the cinematic body.
func (e *Cinematic) SetIsTilted(isTilted bool) {
	e.isTilted = isTilted
}

// Update advances the cinematic physics state using the supplied local Z orientation axis components (ax0, ax1, ax2).
func (e *Cinematic) Update(ax0, ax1, ax2 float64) {
	if e.kinematic || e.invMass == 0.0 {
		return
	}

	if e.keepUpright {
		tiltSq := ax0*ax0 + ax1*ax1
		e.isTilted = tiltSq > uprightTiltSqThreshold || ax2 < uprightAxisZThreshold
	}

	if e.isTilted && e.keepUpright {
		stiffness := uprightGroundStiffness
		damping := uprightGroundDamping
		if !e.onGround {
			stiffness = uprightAirStiffness
			damping = uprightAirDamping
		}
		errX := ax1
		errY := -ax0
		if ax2 < 0.0 {
			lenXY := math.Hypot(errX, errY)
			if lenXY > uprightFlipLenEpsilon {
				errX /= lenXY
				errY /= lenXY
			} else {
				errX = 1.0
			}
		}
		e.wx += (errX*stiffness - e.wx*damping) * e.dt
		e.wy += (errY*stiffness - e.wy*damping) * e.dt
	}

	// Integrate external torque first, then apply energy-preserving gyroscopic precession.
	hasExternalTorque := e.torqueX != 0.0 || e.torqueY != 0.0 || e.torqueZ != 0.0
	if hasExternalTorque {
		ax, ay, az := e.applyWorldInvInertia(e.torqueX, e.torqueY, e.torqueZ)
		e.addClampedAngular(e.dt, ax, ay, az)
	}
	e.integrateGyroscopic()
	// Reset torque accumulators.
	e.torqueX = 0.0
	e.torqueY = 0.0
	e.torqueZ = 0.0

	// Angular damping.
	tiltDamping := e.airAngDamping
	yawDamping := e.airAngDamping
	groundDamping := e.material.GetGroundDamping()
	if e.onGround {
		faceDamping := e.groundYawDamping * e.groundYawDamping
		yawDamping = e.groundYawDamping
		if !e.isTilted || e.keepUpright {
			if e.keepUpright {
				tiltDamping = groundDamping
				yawDamping = faceDamping
			} else {
				// Flat face resting contact strongly damps residual tilt and yaw micro-vibrations.
				tiltDamping = faceDamping
				yawDamping = faceDamping
			}
		} else {
			// Tilted free body touching the ground: apply rolling resistance and stronger low-energy damping.
			tiltDamping = e.groundTiltDamping
			if (e.wx*e.wx+e.wy*e.wy) < lowEnergyGroundTiltSq && (e.vx*e.vx+e.vy*e.vy) < lowEnergyGroundHorizSq {
				tiltDamping = e.lowEnergyTiltDamping
				if e.faceAlignCos > nearFlatFaceAlignCos && math.Abs(e.wz) < lowEnergyYawSpinLimit {
					yawDamping = e.lowEnergyTiltDamping
				}
			}
		}
	}
	e.wx *= tiltDamping
	e.wy *= tiltDamping
	e.wz *= yawDamping

	// Angular velocity limits.
	e.wx = math.Max(-e.maxTiltVel, math.Min(e.maxTiltVel, e.wx))
	e.wy = math.Max(-e.maxTiltVel, math.Min(e.maxTiltVel, e.wy))
	e.wz = math.Max(-e.maxYawVel, math.Min(e.maxYawVel, e.wz))

	// Angular sleep for grounded face-aligned bodies, plus grounded yaw/upright jitter deadzone.
	if !hasExternalTorque && e.onGround && (!e.isTilted || (e.keepUpright && (ax0*ax0+ax1*ax1) < uprightSleepTiltSqThreshold)) {
		if math.Abs(e.wx) < angSleepEpsilon {
			e.wx = 0.0
		}
		if math.Abs(e.wy) < angSleepEpsilon {
			e.wy = 0.0
		}
		if math.Abs(e.wz) < angSleepEpsilon {
			e.wz = 0.0
		}
	} else if !hasExternalTorque && e.onGround && (e.keepUpright || e.faceAlignCos > nearFlatFaceAlignCos) {
		if math.Abs(e.wz) < angSleepEpsilon {
			e.wz = 0.0
		}
	}

	// Integrate linear velocity.
	e.vx += e.ax * e.dt
	e.vy += e.ay * e.dt

	linSpdSq := e.vx*e.vx + e.vy*e.vy
	angSpdSq := e.wx*e.wx + e.wy*e.wy + e.wz*e.wz
	groundedFlat := e.onGround && (e.keepUpright || (!e.isTilted && linSpdSq < e.vMin*e.vMin && angSpdSq < sleepAngVelMaxSq))

	// Check if body is effectively at rest (very low horizontal and angular velocity)
	// but not grounded. This prevents phantom vz accumulation for joint-supported ragdolls.
	// Only apply when vz is already negative (falling) to avoid interfering with upward motion.
	// NOTE: Removed this check as it was blocking gravity for newly spawned entities.
	atRest := false

	if groundedFlat {
		if e.vz < 0.0 {
			e.vz = 0.0
		}
		if e.az > 0.0 {
			e.vz += e.az * e.dt
		}
	} else if atRest {
		// Zero vz for at-rest bodies to prevent gravity accumulation
		e.vz = 0.0
	} else {
		e.vz += (e.az - e.gForce) * e.dt
	}

	// Reset linear acceleration accumulators.
	e.ax = 0.0
	e.ay = 0.0
	e.az = 0.0

	// Grounded sleep check (avoids freezing airborne projectiles at trajectory apex).
	if groundedFlat {
		dx := e.vx * e.dt
		dy := e.vy * e.dt
		dz := e.vz * e.dt
		if math.Abs(dx) < sleepEpsilon && math.Abs(dy) < sleepEpsilon && math.Abs(dz) < sleepEpsilon {
			e.vx = 0.0
			e.vy = 0.0
			e.vz = 0.0
			return
		}
	}

	// Linear damping and planar sleep threshold.
	if e.onGround {
		e.vx *= groundDamping
		e.vy *= groundDamping
		e.vz *= e.airDamping
		if (!groundedFlat) && (e.vx*e.vx+e.vy*e.vy) < 36.0 && (e.wx*e.wx+e.wy*e.wy+e.wz*e.wz) < e.calmAngVelSq {
			damp := e.calmUpdateDamping
			e.vx *= damp
			e.vy *= damp
			e.wx *= damp
			e.wy *= damp
			e.wz *= damp
		}
		if groundedFlat {
			if math.Abs(e.vx) < e.vMin {
				e.vx = 0.0
			}
			if math.Abs(e.vy) < e.vMin {
				e.vy = 0.0
			}
			if e.vz <= 0.0 {
				e.vz = 0.0
			}
		} else if !e.isTilted {
			if math.Abs(e.vx) < e.vMin {
				e.vx = 0.0
			}
			if math.Abs(e.vy) < e.vMin {
				e.vy = 0.0
			}
		}
	} else {
		e.vx *= e.airDamping
		e.vy *= e.airDamping
		e.vz *= e.airDamping
	}

	// Terminal velocity clamping.
	if e.vz < e.terminalZVelocity {
		e.vz = e.terminalZVelocity
	}
}

// WarmStartImpact pre-applies persisted normal and tangential impulses before PGS iterations begin.
func (e *Cinematic) WarmStartImpact(e2 *Cinematic, nx, ny, nz float64, cx1, cy1, cz1 float64, cx2, cy2, cz2 float64, px, py, pz float64, acc *Accumulator) {
	if acc == nil || acc.normal <= 0.0 {
		return
	}
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen <= 0.0 {
		acc.Reset()
		return
	}
	nx /= nLen
	ny /= nLen
	nz /= nLen

	invMass1, invMass2 := e.effectiveContactInvMasses(e2, nz)
	if invMass1 == 0.0 && invMass2 == 0.0 {
		return
	}

	r1x, r1y, r1z := px-cx1, py-cy1, pz-cz1
	r2x, r2y, r2z := px-cx2, py-cy2, pz-cz2

	// Skip warm-starting if the contact point is already separating to prevent injecting kinetic energy.
	vrx := (e.vx + (e.wy*r1z - e.wz*r1y)) - (e2.vx + (e2.wy*r2z - e2.wz*r2y))
	vry := (e.vy + (e.wz*r1x - e.wx*r1z)) - (e2.vy + (e2.wz*r2x - e2.wx*r2z))
	vrz := (e.vz + (e.wx*r1y - e.wy*r1x)) - (e2.vz + (e2.wx*r2y - e2.wy*r2x))
	if vrx*nx+vry*ny+vrz*nz > 0.0 {
		acc.Reset()
		return
	}

	jn := acc.normal
	var u1nx, u1ny, u1nz float64
	var u2nx, u2ny, u2nz float64
	alpha := 1.0
	if invMass1 > 0.0 {
		u1nx, u1ny, u1nz, _ = e.rotationalMass(r1x, r1y, r1z, nx, ny, nz)
		if !e.keepUpright {
			if s := maxAngularImpulseScale(e.wx, jn*u1nx, e.maxTiltVel); s < alpha {
				alpha = s
			}
			if s := maxAngularImpulseScale(e.wy, jn*u1ny, e.maxTiltVel); s < alpha {
				alpha = s
			}
			if s := maxAngularImpulseScale(e.wz, jn*u1nz, e.maxYawVel); s < alpha {
				alpha = s
			}
		}
	}
	if invMass2 > 0.0 {
		u2nx, u2ny, u2nz, _ = e2.rotationalMass(r2x, r2y, r2z, nx, ny, nz)
		if !e2.keepUpright {
			if s := maxAngularImpulseScale(e2.wx, -jn*u2nx, e2.maxTiltVel); s < alpha {
				alpha = s
			}
			if s := maxAngularImpulseScale(e2.wy, -jn*u2ny, e2.maxTiltVel); s < alpha {
				alpha = s
			}
			if s := maxAngularImpulseScale(e2.wz, -jn*u2nz, e2.maxYawVel); s < alpha {
				alpha = s
			}
		}
	}
	if alpha <= 0.0 {
		acc.Reset()
		return
	}
	if alpha < 1.0 {
		jn *= alpha
		acc.normal = jn
		acc.tx *= alpha
		acc.ty *= alpha
		acc.tz *= alpha
	}

	jx, jy, jz := jn*nx, jn*ny, jn*nz
	e.vx += jx * invMass1
	e.vy += jy * invMass1
	e.vz += jz * invMass1
	e2.vx -= jx * invMass2
	e2.vy -= jy * invMass2
	e2.vz -= jz * invMass2

	if invMass1 > 0.0 {
		e.addClampedAngular(jn, u1nx, u1ny, u1nz)
	}
	if invMass2 > 0.0 {
		e2.addClampedAngular(-jn, u2nx, u2ny, u2nz)
	}

	if acc.tx != 0.0 || acc.ty != 0.0 || acc.tz != 0.0 {
		wtx, wty, wtz := acc.tx, acc.ty, acc.tz
		tDotN := wtx*nx + wty*ny + wtz*nz
		wtx -= tDotN * nx
		wty -= tDotN * ny
		wtz -= tDotN * nz
		maxTotalFriction := jn * e.material.CombineFriction(e2.material)
		if tMag := math.Sqrt(wtx*wtx + wty*wty + wtz*wtz); tMag > maxTotalFriction && tMag > 0.0 {
			scale := maxTotalFriction / tMag
			wtx *= scale
			wty *= scale
			wtz *= scale
		}
		acc.tx, acc.ty, acc.tz = wtx, wty, wtz
		fRotBase1 := e.frictionRotBaseScale(nz)
		fRotBase2 := e2.frictionRotBaseScale(-nz)
		e.applyTangentImpulse(e2, invMass1, invMass2, r1x, r1y, r1z, r2x, r2y, r2z, wtx, wty, wtz, fRotBase1, fRotBase2)
	}
}

// effectiveContactInvMasses returns contact inverse masses, grounding the body supported by a floor-like normal.
func (e *Cinematic) effectiveContactInvMasses(e2 *Cinematic, nz float64) (float64, float64) {
	invMass1 := e.invMass
	invMass2 := e2.invMass
	if e.kinematic || e.IsSleeping() {
		invMass1 = 0.0
	}
	if e2.kinematic || e2.IsSleeping() {
		invMass2 = 0.0
	}
	if e2.onGround && nz > floorNormalThreshold {
		invMass2 = 0.0
	} else if e.onGround && nz < -floorNormalThreshold {
		invMass1 = 0.0
	}
	return invMass1, invMass2
}

// applyTangentImpulse applies a tangential contact impulse to both bodies, updating linear and angular motion.
// It returns without changes when the impulse magnitude is too small to provide a stable direction.
func (e *Cinematic) applyTangentImpulse(e2 *Cinematic, invMass1, invMass2, r1x, r1y, r1z, r2x, r2y, r2z, jtx, jty, jtz, fRotBase1, fRotBase2 float64) {
	dtMag := math.Sqrt(jtx*jtx + jty*jty + jtz*jtz)
	if dtMag <= gyroEnergyEpsilon {
		return
	}
	fx := jtx / dtMag
	fy := jty / dtMag
	fz := jtz / dtMag

	e.vx += jtx * invMass1
	e.vy += jty * invMass1
	e.vz += jtz * invMass1
	e2.vx -= jtx * invMass2
	e2.vy -= jty * invMass2
	e2.vz -= jtz * invMass2
	if invMass1 > 0.0 {
		u1fx, u1fy, u1fz, _ := e.rotationalMass(r1x, r1y, r1z, fx, fy, fz)
		e.applyFrictionAngular(dtMag, fRotBase1, u1fx, u1fy, u1fz)
	}
	if invMass2 > 0.0 {
		u2fx, u2fy, u2fz, _ := e2.rotationalMass(r2x, r2y, r2z, fx, fy, fz)
		e2.applyFrictionAngular(-dtMag, fRotBase2, u2fx, u2fy, u2fz)
	}
}

// ResolveImpactAccumulated resolves a 6-DoF rigid-body collision between two Cinematic objects
// using an optional Accumulator for normal/tangential impulses and target restitution velocity across PGS iterations.
func (e *Cinematic) ResolveImpactAccumulated(e2 *Cinematic, nx, ny, nz float64, cx1, cy1, cz1 float64, cx2, cy2, cz2 float64, px, py, pz float64, acc *Accumulator) {
	// Safe normalization before computing lever arms or normal thresholds.
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen <= 0 {
		return
	}

	nx /= nLen
	ny /= nLen
	nz /= nLen

	// Lever arms from the actual collision point to the centers of mass.
	r1x := px - cx1
	r1y := py - cy1
	r1z := pz - cz1

	r2x := px - cx2
	r2y := py - cy2
	r2z := pz - cz2

	// Relative velocity at contact point: v_p = v + ω × r
	vp1x := e.vx + (e.wy*r1z - e.wz*r1y)
	vp1y := e.vy + (e.wz*r1x - e.wx*r1z)
	vp1z := e.vz + (e.wx*r1y - e.wy*r1x)

	vp2x := e2.vx + (e2.wy*r2z - e2.wz*r2y)
	vp2y := e2.vy + (e2.wz*r2x - e2.wx*r2z)
	vp2z := e2.vz + (e2.wx*r2y - e2.wy*r2x)

	vrx := vp1x - vp2x
	vry := vp1y - vp2y
	vrz := vp1z - vp2z
	vRelDotN := vrx*nx + vry*ny + vrz*nz

	hasAcc := acc != nil
	firstIter := !hasAcc || !acc.hasRestTarget
	warmStarted := hasAcc && acc.normal > 0.0
	// If bodies are separating on a fresh non-warm-started contact, no collision to resolve.
	if firstIter && !warmStarted && vRelDotN > 0.0 {
		return
	}

	invMass1, invMass2 := e.effectiveContactInvMasses(e2, nz)

	var targetVelN float64
	if firstIter {
		var actualRestitution float64
		if warmStarted {
			// Persistent contact already carrying load: keep zero restitution bounce.
			actualRestitution = 0.0
			targetVelN = 0.0
		} else {
			// Restitution combining with threshold (micro-bounce slop), evaluated once per contact.
			actualRestitution = e.material.CombineRestitution(e2.material)
			if math.Abs(actualRestitution) > restitutionEpsilon {
				restitutionSlop := restitutionSlopGravityFactor * math.Max(e.gForce, e2.gForce) * e.dt
				if restitutionSlop < minRestitutionSlop {
					restitutionSlop = minRestitutionSlop
				}
				if math.Abs(vRelDotN) < restitutionSlop || (e.onGround && nz > groundedImpactNormalThreshold) || (e2.onGround && nz < -groundedImpactNormalThreshold) {
					actualRestitution = 0.0
				}
			} else {
				actualRestitution = 0.0
			}
			targetVelN = -actualRestitution * vRelDotN
		}
		if hasAcc {
			acc.restTarget = targetVelN
			acc.hasRestTarget = true
		}
	} else {
		targetVelN = acc.restTarget
	}

	jDir := targetVelN - vRelDotN
	var u1nx, u1ny, u1nz, rotMass1N float64
	if invMass1 > 0.0 {
		u1nx, u1ny, u1nz, rotMass1N = e.clampedRotationalMass(r1x, r1y, r1z, nx, ny, nz, jDir)
	}

	var u2nx, u2ny, u2nz, rotMass2N float64
	if invMass2 > 0.0 {
		u2nx, u2ny, u2nz, rotMass2N = e2.clampedRotationalMass(r2x, r2y, r2z, nx, ny, nz, -jDir)
	}

	effMassN := invMass1 + invMass2 + rotMass1N + rotMass2N
	if effMassN <= 0.0 {
		return
	}

	// Unilateral accumulated normal impulse clamping (acc.normal >= 0):
	// allows trimming back excess warm-start/previous-iteration load without pulling.
	rawJ := (targetVelN - vRelDotN) / effMassN
	var j float64
	if hasAcc {
		oldAcc := acc.normal
		candAcc := oldAcc + rawJ
		if candAcc < 0.0 {
			candAcc = 0.0
		}
		acc.normal = candAcc
		j = candAcc - oldAcc
	} else {
		j = math.Max(0.0, rawJ)
	}
	if j != 0.0 {
		// Apply normal impulse delta to linear and angular velocities.
		jx := j * nx
		jy := j * ny
		jz := j * nz
		e.vx += jx * invMass1
		e.vy += jy * invMass1
		e.vz += jz * invMass1
		e2.vx -= jx * invMass2
		e2.vy -= jy * invMass2
		e2.vz -= jz * invMass2

		if invMass1 > 0.0 {
			e.addClampedAngular(j, u1nx, u1ny, u1nz)
		}
		if invMass2 > 0.0 {
			e2.addClampedAngular(-j, u2nx, u2ny, u2nz)
		}
	}
	hasAccT := hasAcc && (acc.tx != 0.0 || acc.ty != 0.0 || acc.tz != 0.0)
	if j <= 0.0 && (!hasAcc || (acc.normal <= 0.0 && !hasAccT)) {
		return
	}

	// Tangential impulse (Coulomb friction): recalculate relative velocity after normal impulse.
	vp1x = e.vx + (e.wy*r1z - e.wz*r1y)
	vp1y = e.vy + (e.wz*r1x - e.wx*r1z)
	vp1z = e.vz + (e.wx*r1y - e.wy*r1x)

	vp2x = e2.vx + (e2.wy*r2z - e2.wz*r2y)
	vp2y = e2.vy + (e2.wz*r2x - e2.wx*r2z)
	vp2z = e2.vz + (e2.wx*r2y - e2.wy*r2x)

	vrx = vp1x - vp2x
	vry = vp1y - vp2y
	vrz = vp1z - vp2z
	vRelDotNPost := vrx*nx + vry*ny + vrz*nz

	// Find tangent vector.
	tx := vrx - (vRelDotNPost * nx)
	ty := vry - (vRelDotNPost * ny)
	tz := vrz - (vRelDotNPost * nz)

	tLen := math.Sqrt(tx*tx + ty*ty + tz*tz)
	if tLen <= tangentLenEpsilon {
		// If normal impulse clamped down to 0, still unwind any lingering warm-started tangential impulse.
		if hasAcc && acc.normal <= 0.0 && hasAccT {
			jtx, jty, jtz := -acc.tx, -acc.ty, -acc.tz
			acc.tx, acc.ty, acc.tz = 0.0, 0.0, 0.0
			fRotBase1 := e.frictionRotBaseScale(nz)
			fRotBase2 := e2.frictionRotBaseScale(-nz)
			e.applyTangentImpulse(e2, invMass1, invMass2, r1x, r1y, r1z, r2x, r2y, r2z, jtx, jty, jtz, fRotBase1, fRotBase2)
		}
		return
	}

	tx /= tLen
	ty /= tLen
	tz /= tLen

	var u1tx, u1ty, u1tz, rotMass1T float64
	if invMass1 > 0.0 {
		u1tx, u1ty, u1tz, rotMass1T = e.rotationalMass(r1x, r1y, r1z, tx, ty, tz)
	}

	var u2tx, u2ty, u2tz, rotMass2T float64
	if invMass2 > 0.0 {
		u2tx, u2ty, u2tz, rotMass2T = e2.rotationalMass(r2x, r2y, r2z, tx, ty, tz)
	}

	fRotBase1 := e.frictionRotBaseScale(nz)
	fRotBase2 := e2.frictionRotBaseScale(-nz)
	// t points along post-normal vRel_T (vRelDotT > 0), so the braking impulse candJt = -vRelDotT/effMassT is negative:
	// e receives +candJt*t along -t (dW1 aligned with -u1t), while e2 receives -candJt*t along +t (dW2 aligned with +u2t).
	fRotEff1 := frictionEffectiveScale(fRotBase1, e.wx, e.wy, e.wz, -u1tx, -u1ty, -u1tz)
	fRotEff2 := frictionEffectiveScale(fRotBase2, e2.wx, e2.wy, e2.wz, u2tx, u2ty, u2tz)

	effMassT := invMass1 + invMass2 + fRotEff1*rotMass1T + fRotEff2*rotMass2T
	if effMassT <= 0.0 {
		return
	}

	vRelDotT := vrx*tx + vry*ty + vrz*tz
	candJt := -vRelDotT / effMassT
	// Friction mixing: explicit contact material properties.
	mu := e.material.CombineFriction(e2.material)
	var jtx, jty, jtz float64
	if hasAcc {
		// Clamp the total 3D tangent impulse across solver iterations within the Coulomb cone.
		oldTx, oldTy, oldTz := acc.tx, acc.ty, acc.tz
		oldDotN := oldTx*nx + oldTy*ny + oldTz*nz
		oldTx -= oldDotN * nx
		oldTy -= oldDotN * ny
		oldTz -= oldDotN * nz

		newTx := oldTx + candJt*tx
		newTy := oldTy + candJt*ty
		newTz := oldTz + candJt*tz
		maxTotalFriction := acc.normal * mu
		if totalMag := math.Sqrt(newTx*newTx + newTy*newTy + newTz*newTz); totalMag > maxTotalFriction && totalMag > 0.0 {
			scale := maxTotalFriction / totalMag
			newTx *= scale
			newTy *= scale
			newTz *= scale
		}
		acc.tx, acc.ty, acc.tz = newTx, newTy, newTz
		jtx = newTx - oldTx
		jty = newTy - oldTy
		jtz = newTz - oldTz
	} else {
		maxFriction := j * mu
		jt := candJt
		// Clamp tangential impulse within Coulomb cone.
		if math.Abs(jt) > maxFriction {
			jt = math.Copysign(maxFriction, jt)
		}
		jtx = jt * tx
		jty = jt * ty
		jtz = jt * tz
	}

	e.applyTangentImpulse(e2, invMass1, invMass2, r1x, r1y, r1z, r2x, r2y, r2z, jtx, jty, jtz, fRotBase1, fRotBase2)
}

// ResolveElasticPenetration computes positional correction for overlapping cinematic bodies along a collision normal.
// It returns each body's correction amount and whether a correction should be applied.
func (e *Cinematic) ResolveElasticPenetration(other *Cinematic, otherFloor bool, nx, ny, nz float64, penetration float64) (float64, float64, bool) {
	return e.ResolveElasticPenetrationConstrained(other, false, otherFloor, nx, ny, nz, penetration, true, true)
}

// ResolveElasticPenetrationConstrained splits positional correction between e (along +n) and other (along -n),
// treating pinned/blocked directions (selfMovable == false or otherMovable == false) as having infinite mass.
func (e *Cinematic) ResolveElasticPenetrationConstrained(other *Cinematic, selfFloor, otherFloor bool, nx, ny, nz float64, penetration float64, selfMovable, otherMovable bool) (float64, float64, bool) {
	depth := penetration - defaultPenetrationSlop
	if depth <= 0.0 {
		return 0, 0, false
	}
	invMass1 := e.GetInvMass()
	invMass2 := other.GetInvMass()
	// Kinematic or static-supported bodies behave as infinite mass along blocked axes.
	if e.kinematic || e.IsSleeping() || !selfMovable || ((selfFloor || e.IsOnGround()) && nz < -floorNormalThreshold) {
		invMass1 = 0.0
	}
	if other.kinematic || other.IsSleeping() || !otherMovable || ((otherFloor || other.IsOnGround()) && nz > floorNormalThreshold) {
		invMass2 = 0.0
	}
	invMassSum := invMass1 + invMass2
	if invMassSum <= 0.0 && !e.kinematic && !other.kinematic && !e.IsSleeping() && !other.IsSleeping() && !e.keepUpright && !other.keepUpright {
		if nz > floorNormalThreshold {
			invMass1 = e.invMass
		} else if nz < -floorNormalThreshold {
			invMass2 = other.invMass
		} else {
			invMass1 = e.invMass
			invMass2 = other.invMass
		}
		invMassSum = invMass1 + invMass2
	}
	if invMassSum <= 0.0 {
		return 0, 0, false
	}
	correction := depth * posCorrectionFactor
	p1 := correction * (invMass1 / invMassSum)
	p2 := correction * (invMass2 / invMassSum)

	const supportSlopeMinNZ = 0.25
	if nz > supportSlopeMinNZ && (otherFloor || other.IsOnGround()) && e.vz < 0.0 {
		if (!e.isTilted || e.keepUpright) && nz > floorNormalThreshold {
			e.vz = 0.0
		} else {
			e.bleedDownwardSinkingVel(nz, p1)
		}
	} else if nz < -supportSlopeMinNZ && (selfFloor || e.IsOnGround()) && other.vz < 0.0 {
		if (!other.isTilted || other.keepUpright) && nz < -floorNormalThreshold {
			other.vz = 0.0
		} else {
			other.bleedDownwardSinkingVel(-nz, p2)
		}
	}

	return p1, p2, true
}

// bleedDownwardSinkingVel damps unresolved downward Z velocity proportional to upward positional
// recovery without ever injecting lateral (vx, vy) momentum across multi-contact wedges.
func (e *Cinematic) bleedDownwardSinkingVel(upNZ, p float64) {
	if p <= 0.0 || e.dt <= 0.0 || e.vz >= 0.0 {
		return
	}
	e.vz = math.Min(0.0, e.vz+(p*upNZ)/e.dt)
}

// ResolveInelasticPenetration computes full rigid positional projection out of static walls, floors, and ceilings.
func (e *Cinematic) ResolveInelasticPenetration(nz float64, pen float64) (float64, bool) {
	pen -= staticPenetrationSlop
	if pen <= 0.0 {
		return 0, false
	}
	if nz > floorNormalThreshold && e.vz < 0.0 {
		if !e.isTilted || e.keepUpright {
			e.vz = 0.0
		} else if e.dt > 0.0 {
			e.vz = math.Min(0.0, e.vz+(pen*nz)/e.dt)
		}
	}
	return pen, true
}

// rotationalMass returns the inverse-inertia response for r x d and its rotational effective mass contribution.
func (e *Cinematic) rotationalMass(rx, ry, rz float64, dx, dy, dz float64) (float64, float64, float64, float64) {
	if e.keepUpright {
		return 0.0, 0.0, 0.0, 0.0
	}
	cx := ry*dz - rz*dy
	cy := rz*dx - rx*dz
	cz := rx*dy - ry*dx
	ux, uy, uz := e.applyWorldInvInertia(cx, cy, cz)
	mass := cx*ux + cy*uy + cz*uz
	return ux, uy, uz, mass
}

// clampedRotationalMass excludes angular velocity axes already saturated against maxTiltVel/maxYawVel
// in the candidate impulse direction jDir so normal effective mass stays consistent with clamped spin.
func (e *Cinematic) clampedRotationalMass(rx, ry, rz, dx, dy, dz, jDir float64) (float64, float64, float64, float64) {
	if e.keepUpright {
		return 0.0, 0.0, 0.0, 0.0
	}
	cx := ry*dz - rz*dy
	cy := rz*dx - rx*dz
	cz := rx*dy - ry*dx
	ux, uy, uz := e.applyWorldInvInertia(cx, cy, cz)
	if isAxisSaturated(e.wx, jDir*ux, e.maxTiltVel) {
		ux = 0.0
	}
	if isAxisSaturated(e.wy, jDir*uy, e.maxTiltVel) {
		uy = 0.0
	}
	if isAxisSaturated(e.wz, jDir*uz, e.maxYawVel) {
		uz = 0.0
	}
	mass := cx*ux + cy*uy + cz*uz
	if mass < 0.0 {
		mass = 0.0
	}
	return ux, uy, uz, mass
}

func isAxisSaturated(w, dW, limit float64) bool {
	return (dW > 0.0 && w >= limit-angLimitEpsilon) || (dW < 0.0 && w <= -limit+angLimitEpsilon)
}

func maxAngularImpulseScale(w, dW, limit float64) float64 {
	if dW > 0.0 {
		avail := limit - w
		if avail <= 0.0 {
			return 0.0
		}
		if avail < dW {
			return avail / dW
		}
	} else if dW < 0.0 {
		avail := -limit - w
		if avail >= 0.0 {
			return 0.0
		}
		if avail > dW {
			return avail / dW
		}
	}
	return 1.0
}

// SnapshotPreSolve stores the entity's pre-solver linear and angular velocities for accurate impact reporting.
func (e *Cinematic) SnapshotPreSolve() {
	e.preSolveVx, e.preSolveVy, e.preSolveVz = e.vx, e.vy, e.vz
	e.preSolveWx, e.preSolveWy, e.preSolveWz = e.wx, e.wy, e.wz
	e.hasPreSolve = true
}

// ClearPreSolve invalidates the captured pre-solver velocity snapshot.
func (e *Cinematic) ClearPreSolve() {
	e.hasPreSolve = false
}

func (e *Cinematic) impactVelocities() (float64, float64, float64, float64, float64, float64) {
	if e.hasPreSolve {
		return e.preSolveVx, e.preSolveVy, e.preSolveVz, e.preSolveWx, e.preSolveWy, e.preSolveWz
	}
	return e.vx, e.vy, e.vz, e.wx, e.wy, e.wz
}

func normalizeImpactNormal(nx, ny, nz float64) (float64, float64, float64, bool) {
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen <= 0.0 {
		return 0.0, 0.0, 0.0, false
	}
	return nx / nLen, ny / nLen, nz / nLen, true
}

func (e *Cinematic) impactPointContribution(cx, cy, cz, px, py, pz, nx, ny, nz float64) (vpx, vpy, vpz, massInv float64) {
	vx, vy, vz, wx, wy, wz := e.impactVelocities()
	rx, ry, rz := px-cx, py-cy, pz-cz
	vpx = vx + (wy*rz - wz*ry)
	vpy = vy + (wz*rx - wx*rz)
	vpz = vz + (wx*ry - wy*rx)
	massInv = e.invMass
	if !e.keepUpright {
		_, _, _, rot := e.rotationalMass(rx, ry, rz, nx, ny, nz)
		massInv += rot
	}
	return vpx, vpy, vpz, massInv
}

func normalImpactEnergy(vClose, effMassInv float64) float64 {
	if vClose <= 0.0 || effMassInv <= 0.0 {
		return 0.0
	}
	return 0.5 * (vClose * vClose / effMassInv) * invWorldUnitsSq
}

// ComputeNormalKineticImpact computes physical impact energy (Joules, 50 units/m) from pre-solve
// closing normal velocity at the contact point (px, py, pz) along normal (nx, ny, nz).
func (e *Cinematic) ComputeNormalKineticImpact(other *Cinematic, nx, ny, nz, cx1, cy1, cz1, cx2, cy2, cz2, px, py, pz float64) float64 {
	if other == nil || e.mass <= 0.0 || other.mass <= 0.0 {
		return 0.0
	}
	nx, ny, nz, ok := normalizeImpactNormal(nx, ny, nz)
	if !ok {
		return 0.0
	}
	vp1x, vp1y, vp1z, invM1 := e.impactPointContribution(cx1, cy1, cz1, px, py, pz, nx, ny, nz)
	vp2x, vp2y, vp2z, invM2 := other.impactPointContribution(cx2, cy2, cz2, px, py, pz, nx, ny, nz)
	vClose := -((vp1x-vp2x)*nx + (vp1y-vp2y)*ny + (vp1z-vp2z)*nz)
	return normalImpactEnergy(vClose, invM1+invM2)
}

// ComputeStaticNormalKineticImpact computes physical impact energy (Joules, 50 units/m) from pre-solve
// closing normal velocity against an immovable static surface at contact point (px, py, pz) along normal (nx, ny, nz).
func (e *Cinematic) ComputeStaticNormalKineticImpact(nx, ny, nz, cx1, cy1, cz1, px, py, pz float64) float64 {
	if e.mass <= 0.0 {
		return 0.0
	}
	nx, ny, nz, ok := normalizeImpactNormal(nx, ny, nz)
	if !ok {
		return 0.0
	}
	vp1x, vp1y, vp1z, invM1 := e.impactPointContribution(cx1, cy1, cz1, px, py, pz, nx, ny, nz)
	vClose := -(vp1x*nx + vp1y*ny + vp1z*nz)
	return normalImpactEnergy(vClose, invM1)
}

// addClampedAngular adds a scaled angular impulse and clamps tilt and yaw velocities to their limits.
func (e *Cinematic) addClampedAngular(scale, ux, uy, uz float64) {
	e.wx = math.Max(-e.maxTiltVel, math.Min(e.maxTiltVel, e.wx+scale*ux))
	e.wy = math.Max(-e.maxTiltVel, math.Min(e.maxTiltVel, e.wy+scale*uy))
	e.wz = math.Max(-e.maxYawVel, math.Min(e.maxYawVel, e.wz+scale*uz))
}

// frictionRotBaseScale returns the low-energy rotational attenuation factor for floor friction impulses.
func (e *Cinematic) frictionRotBaseScale(floorNz float64) float64 {
	if !e.keepUpright && floorNz > floorNormalThreshold {
		vHorizSq := e.vx*e.vx + e.vy*e.vy
		wTiltSq := e.wx*e.wx + e.wy*e.wy
		if vHorizSq < frictionLowEnergyHorizSq && wTiltSq < frictionLowEnergyTiltSq {
			if !e.isTilted || e.faceAlignCos > nearFlatFaceAlignCos {
				// Flat/near-flat sliding on floor at low energy: support polygon resists tipping torque.
				return 0.0
			} else if vHorizSq < lowEnergyGroundHorizSq {
				// Low-energy rolling/sliding on edge: attenuate friction-to-tipping conversion.
				return frictionEdgeRotScale
			}
		}
	}
	return 1.0
}

// frictionEffectiveScale returns the rotational denominator scale matching applyFrictionAngular for spin-up vs braking.
func frictionEffectiveScale(baseScale, wx, wy, wz, ux, uy, uz float64) float64 {
	if baseScale >= 1.0 {
		return 1.0
	}
	// If candidate impulse spins up tilt (or tilt is zero), keep denominator consistent with attenuated torque.
	if (wx*ux+wy*uy) >= 0.0 && wz*uz >= 0.0 {
		return baseScale
	}
	return 1.0
}

// applyFrictionAngular applies a tangential friction impulse to angular velocity, limiting tilt and yaw spin.
func (e *Cinematic) applyFrictionAngular(jt, frictionRotScale, utx, uty, utz float64) {
	dWx := jt * utx
	dWy := jt * uty
	dWz := jt * utz
	preTiltSq := e.wx*e.wx + e.wy*e.wy
	nwx := e.wx + dWx
	nwy := e.wy + dWy
	nwz := e.wz + dWz
	// Allow full braking of existing spin; attenuate only friction that would spin up tilt or yaw.
	if frictionRotScale < 1.0 {
		if (nwx*nwx + nwy*nwy) > preTiltSq {
			nwx = e.wx + dWx*frictionRotScale
			nwy = e.wy + dWy*frictionRotScale
		}
		if (nwz * nwz) > (e.wz * e.wz) {
			nwz = e.wz + dWz*frictionRotScale
		}
	}
	e.wx = math.Max(-e.maxTiltVel, math.Min(e.maxTiltVel, nwx))
	e.wy = math.Max(-e.maxTiltVel, math.Min(e.maxTiltVel, nwy))
	e.wz = math.Max(-e.maxYawVel, math.Min(e.maxYawVel, nwz))
}

// integrateGyroscopic advances angular velocity due to gyroscopic precession using a midpoint step.
// It projects explicit integration results back to the initial rotational energy when needed.
func (e *Cinematic) integrateGyroscopic() {
	lx, ly, lz := e.world.MultiplySymmetric(e.wx, e.wy, e.wz)
	t0 := e.wx*lx + e.wy*ly + e.wz*lz
	if t0 <= gyroEnergyEpsilon {
		return
	}
	// Midpoint step for Euler's equation: dω/dt = -I_world^-1 * (ω × L).
	ax, ay, az := e.gyroscopicAccel(e.wx, e.wy, e.wz, lx, ly, lz)
	halfDt := 0.5 * e.dt
	mwx := e.wx + ax*halfDt
	mwy := e.wy + ay*halfDt
	mwz := e.wz + az*halfDt

	mlx, mly, mlz := e.world.MultiplySymmetric(mwx, mwy, mwz)
	ax, ay, az = e.gyroscopicAccel(mwx, mwy, mwz, mlx, mly, mlz)

	nwx := e.wx + ax*e.dt
	nwy := e.wy + ay*e.dt
	nwz := e.wz + az*e.dt
	nlx, nly, nlz := e.world.MultiplySymmetric(nwx, nwy, nwz)
	// Explicit steps can add numerical energy; project back onto the initial energy ellipsoid.
	t1 := nwx*nlx + nwy*nly + nwz*nlz
	if t1 > t0 && t1 > gyroEnergyEpsilon {
		scale := math.Sqrt(t0 / t1)
		nwx *= scale
		nwy *= scale
		nwz *= scale
	}
	e.wx, e.wy, e.wz = nwx, nwy, nwz
}

// gyroscopicAccel returns angular acceleration from the gyroscopic term using world-space angular velocity and momentum.
func (e *Cinematic) gyroscopicAccel(wx, wy, wz, lx, ly, lz float64) (float64, float64, float64) {
	gx := wy*lz - wz*ly
	gy := wz*lx - wx*lz
	gz := wx*ly - wy*lx
	return e.applyWorldInvInertia(-gx, -gy, -gz)
}
