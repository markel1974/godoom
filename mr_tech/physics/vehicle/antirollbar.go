package vehicle

import "github.com/markel1974/godoom/mr_tech/physics/rigid_body"

// AntiRollBar applies axle-wise roll-resisting force pairs F = k * (xL - xR) directly at chassis hardpoints.
type AntiRollBar struct {
	differential   *Differential
	frontStiffness float64 // Front axle anti-roll bar stiffness (N/m)
	rearStiffness  float64 // Rear axle anti-roll bar stiffness (N/m)
}

// NewAntiRollBar creates an anti-roll bar using the given differential and coupling stiffness for both axles.
func NewAntiRollBar(differential *Differential, stiffness float64) *AntiRollBar {
	return &AntiRollBar{
		differential:   differential,
		frontStiffness: stiffness,
		rearStiffness:  stiffness,
	}
}

// GetStiffness returns the front anti-roll bar coupling stiffness in N/m.
func (d *AntiRollBar) GetStiffness() float64 {
	return d.frontStiffness
}

// SetStiffness sets the anti-roll bar coupling stiffness in newtons per meter for both axles.
func (d *AntiRollBar) SetStiffness(stiffness float64) {
	d.frontStiffness = stiffness
	d.rearStiffness = stiffness
}

// SetAxleStiffness configures independent front and rear anti-roll bar stiffnesses (N/m).
func (d *AntiRollBar) SetAxleStiffness(frontStiffness, rearStiffness float64) {
	d.frontStiffness = frontStiffness
	d.rearStiffness = rearStiffness
}

// Compute applies equal-and-opposite anti-roll bar forces directly to the chassis hardpoints on both axles.
func (d *AntiRollBar) Compute(entity *rigid_body.Entity, cx, cy, cz, a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z float64) {
	if d.frontStiffness > 0.0 {
		d.applyAntiRollAxle(entity, true, d.frontStiffness, cx, cy, cz, a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z)
	}
	if d.rearStiffness > 0.0 {
		d.applyAntiRollAxle(entity, false, d.rearStiffness, cx, cy, cz, a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z)
	}
}

// applyAntiRollAxle applies anti-roll coupling to the selected front or rear axle.
func (d *AntiRollBar) applyAntiRollAxle(entity *rigid_body.Entity, isFront bool, stiffness, cx, cy, cz, a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z float64) {
	var wL, wR *Wheel
	wheelsLen := d.differential.GetWheelsLen()
	for i := range wheelsLen {
		wheel := d.differential.GetWheelAt(i)
		if wheel.IsFront() != isFront {
			continue
		}
		hardpointY := wheel.GetHardPointY()
		if hardpointY > 0.0 {
			wL = wheel
		} else if hardpointY < 0.0 {
			wR = wheel
		}
		if wL != nil && wR != nil {
			d.applyAntiRollPair(entity, wL, wR, stiffness, cx, cy, cz, a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z)
			return
		}
	}
}

// applyAntiRollPair applies F_ARB = k_ARB * (xL - xR) directly to both left and right chassis mount points,
// preserving the pure roll reaction moment with zero net vertical force even when one wheel is airborne.
func (d *AntiRollBar) applyAntiRollPair(entity *rigid_body.Entity, wL, wR *Wheel, stiffness, cx, cy, cz, a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z float64) {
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

	antiRollForce := (dispL - dispR) * stiffness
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

	fx := a2x * antiRollForce
	fy := a2y * antiRollForce
	fz := a2z * antiRollForce

	lx := cx + wL.hardpointX*a0x + wL.hardpointY*a1x + wL.hardpointZ*a2x
	ly := cy + wL.hardpointX*a0y + wL.hardpointY*a1y + wL.hardpointZ*a2y
	lz := cz + wL.hardpointX*a0z + wL.hardpointY*a1z + wL.hardpointZ*a2z
	entity.AddForceAtPoint(fx, fy, fz, lx, ly, lz)

	rx := cx + wR.hardpointX*a0x + wR.hardpointY*a1x + wR.hardpointZ*a2x
	ry := cy + wR.hardpointX*a0y + wR.hardpointY*a1y + wR.hardpointZ*a2y
	rz := cz + wR.hardpointX*a0z + wR.hardpointY*a1z + wR.hardpointZ*a2z
	entity.AddForceAtPoint(-fx, -fy, -fz, rx, ry, rz)
}
