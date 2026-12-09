package vehicle

// AntiRollBar applies axle-wise suspension force coupling F = k * (xL - xR) to reduce body roll.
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

// Compute applies anti-roll coupling to the front and rear axles when stiffness is positive.
func (d *AntiRollBar) Compute() {
	if d.frontStiffness > 0.0 {
		d.applyAntiRollAxle(true, d.frontStiffness)
	}
	if d.rearStiffness > 0.0 {
		d.applyAntiRollAxle(false, d.rearStiffness)
	}
}

// applyAntiRollAxle applies anti-roll coupling to the selected front or rear axle.
func (d *AntiRollBar) applyAntiRollAxle(isFront bool, stiffness float64) {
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
			d.applyAntiRollPair(wL, wR, stiffness)
			return
		}
	}
}

// applyAntiRollPair applies F_ARB = k_ARB * (xL - xR) using physical suspension compression displacement.
// Equal and opposite forces resist roll when one side compresses more than the other.
func (d *AntiRollBar) applyAntiRollPair(wL, wR *Wheel, stiffness float64) {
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
	if wL.inContact {
		wL.suspension.AddForce(antiRollForce)
	}
	if wR.inContact {
		wR.suspension.AddForce(-antiRollForce)
	}
}
