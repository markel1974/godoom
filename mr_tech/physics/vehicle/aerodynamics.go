package vehicle

import "math"

// Aerodynamics models per-axle aerodynamic downforce and quadratic air drag.
// Front and rear downforce are applied at each axle's longitudinal offset along -a2,
// generating natural aero pitch balance and high-speed tire load transfer.
type Aerodynamics struct {
	ctx                *Context
	frontDownforce     float64 // Front axle downforce coefficient (N / (u/s)^2)
	rearDownforce      float64 // Rear axle downforce coefficient (N / (u/s)^2)
	dragCoeff          float64 // Quadratic aerodynamic drag coefficient (N / (u/s)^2)
	lastFrontDownforce float64 // Telemetry: last applied front downforce (N)
	lastRearDownforce  float64 // Telemetry: last applied rear downforce (N)
	lastDragForce      float64 // Telemetry: last applied drag magnitude (N)
}

// NewAerodynamics creates an Aerodynamics controller with the given front/rear downforce and drag coefficients.
func NewAerodynamics(frontDownforce, rearDownforce, dragCoeff float64) *Aerodynamics {
	return &Aerodynamics{
		frontDownforce: math.Max(0.0, frontDownforce),
		rearDownforce:  math.Max(0.0, rearDownforce),
		dragCoeff:      math.Max(0.0, dragCoeff),
	}
}

// Mount associates the aerodynamics controller with the shared vehicle context.
func (a *Aerodynamics) Mount(ctx *Context) {
	a.ctx = ctx
}

// SetDownforce sets separate front and rear axle downforce coefficients.
func (a *Aerodynamics) SetDownforce(front, rear float64) {
	a.frontDownforce = math.Max(0.0, front)
	a.rearDownforce = math.Max(0.0, rear)
}

// SetDrag sets the quadratic aerodynamic drag coefficient.
func (a *Aerodynamics) SetDrag(dragCoeff float64) {
	a.dragCoeff = math.Max(0.0, dragCoeff)
}

// GetLastForces returns the last computed front downforce, rear downforce, and drag force magnitude (N).
func (a *Aerodynamics) GetLastForces() (frontDownforce, rearDownforce, dragForce float64) {
	return a.lastFrontDownforce, a.lastRearDownforce, a.lastDragForce
}

// Compute applies per-axle aerodynamic downforce along -a2 and quadratic drag opposing velocity.
func (a *Aerodynamics) Compute(frontDist, rearDist float64) {
	a.lastFrontDownforce = 0.0
	a.lastRearDownforce = 0.0
	a.lastDragForce = 0.0
	if a.ctx == nil {
		return
	}

	ent := a.ctx.GetEntity()
	vx, vy, vz := a.ctx.GetVelocity()
	speedSq := vx*vx + vy*vy + vz*vz
	if speedSq <= 1e-8 {
		return
	}

	a0x, a0y, a0z, _, _, _, a2x, a2y, a2z := a.ctx.GetAxes()
	cx, cy, cz := a.ctx.GetCenter()

	if a.frontDownforce > 0.0 {
		fFront := a.frontDownforce * speedSq
		a.lastFrontDownforce = fFront
		ent.AddForceAtPoint(-a2x*fFront, -a2y*fFront, -a2z*fFront,
			cx+frontDist*a0x, cy+frontDist*a0y, cz+frontDist*a0z)
	}
	if a.rearDownforce > 0.0 {
		fRear := a.rearDownforce * speedSq
		a.lastRearDownforce = fRear
		ent.AddForceAtPoint(-a2x*fRear, -a2y*fRear, -a2z*fRear,
			cx-rearDist*a0x, cy-rearDist*a0y, cz-rearDist*a0z)
	}
	if a.dragCoeff > 0.0 {
		speed := math.Sqrt(speedSq)
		dragMag := a.dragCoeff * speedSq
		a.lastDragForce = dragMag
		invSpeed := 1.0 / speed
		ent.AddForce(-vx*invSpeed*dragMag, -vy*invSpeed*dragMag, -vz*invSpeed*dragMag)
	}
}
