package vehicle

import "fmt"

// AntiRollBar applies axle-wise roll-resisting force pairs F = k * (xL - xR) directly at chassis hardpoints.
type AntiRollBar struct {
	ctx       *Context
	stiffness float64 // axle anti-roll bar stiffness (N/m)
	wL, wR    *Wheel
}

// NewAntiRollBar creates an anti-roll bar for the given wheels with the same stiffness on both axles.
func NewAntiRollBar(stiffness float64) *AntiRollBar {
	return &AntiRollBar{
		stiffness: stiffness,
	}
}

// Mount attaches the simulation context used by the anti-roll bar.
func (d *AntiRollBar) Mount(ctx *Context) {
	d.ctx = ctx
}

// AddWheel assigns wheel to the left or right side of the anti-roll bar.
func (d *AntiRollBar) AddWheel(wheel *Wheel, left bool) {
	if left {
		d.wL = wheel
	} else {
		d.wR = wheel
	}
}

// GetStiffness returns the front anti-roll bar coupling stiffness in N/m.
func (d *AntiRollBar) GetStiffness() float64 {
	return d.stiffness
}

// SetStiffness sets the anti-roll bar coupling stiffness in newtons per meter for both axles.
func (d *AntiRollBar) SetStiffness(stiffness float64) {
	d.stiffness = stiffness
}

// Compute applies equal-and-opposite anti-roll bar forces directly to the chassis hardpoints on both axles.
func (d *AntiRollBar) Compute() {
	if d.stiffness <= 0.0 {
		return
	}
	if d.wL == nil || d.wR == nil {
		fmt.Println("MISSING ANTI-ROLL BAR CONFIGURATION")
		return
	}
	d.applyAntiRollPair(d.wL, d.wR)
}

// applyAntiRollPair applies F_ARB = k_ARB * (xL - xR) directly to both left and right chassis mount points,
// preserving the pure roll reaction moment with zero net vertical force even when one wheel is airborne.
func (d *AntiRollBar) applyAntiRollPair(wL, wR *Wheel) {
	if !wL.inContact && !wR.inContact {
		return
	}
	dispL := -wL.suspension.GetMaxTravel()
	if wL.inContact {
		dispL = wL.suspension.GetRestLength() - wL.suspension.GetLength()
	}
	dispR := -wR.suspension.GetMaxTravel()
	if wR.inContact {
		dispR = wR.suspension.GetRestLength() - wR.suspension.GetLength()
	}
	antiRollForce := (dispL - dispR) * d.stiffness
	if antiRollForce == 0.0 {
		return
	}
	// Propagate normal-load transfer to grounded tires (+antiRollForce on compressed side, - on unloaded side)
	if wL.inContact {
		wL.SetAntiRollLoad(antiRollForce)
	}
	if wR.inContact {
		wR.SetAntiRollLoad(-antiRollForce)
	}
	ent := d.ctx.GetEntity()
	a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z := d.ctx.GetAxes()
	cx, cy, cz := d.ctx.GetCenter()

	fx := a2x * antiRollForce
	fy := a2y * antiRollForce
	fz := a2z * antiRollForce

	lx := cx + wL.hardpointX*a0x + wL.hardpointY*a1x + wL.hardpointZ*a2x
	ly := cy + wL.hardpointX*a0y + wL.hardpointY*a1y + wL.hardpointZ*a2y
	lz := cz + wL.hardpointX*a0z + wL.hardpointY*a1z + wL.hardpointZ*a2z
	ent.AddForceAtPoint(fx, fy, fz, lx, ly, lz)

	rx := cx + wR.hardpointX*a0x + wR.hardpointY*a1x + wR.hardpointZ*a2x
	ry := cy + wR.hardpointX*a0y + wR.hardpointY*a1y + wR.hardpointZ*a2y
	rz := cz + wR.hardpointX*a0z + wR.hardpointY*a1z + wR.hardpointZ*a2z
	ent.AddForceAtPoint(-fx, -fy, -fz, rx, ry, rz)
}
