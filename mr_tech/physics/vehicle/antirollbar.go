package vehicle

// AntiRollBar applies axle-wise suspension force coupling to reduce body roll.
type AntiRollBar struct {
	differential *Differential
	stiffness    float64 // Anti-roll bar coupling stiffness (N/m)
}

// NewAntiRollBar creates an anti-roll bar using the given differential and coupling stiffness.
func NewAntiRollBar(differential *Differential, stiffness float64) *AntiRollBar {
	return &AntiRollBar{
		differential: differential,
		stiffness:    stiffness,
	}
}

// GetStiffness returns the anti-roll bar coupling stiffness in N/m.
func (d *AntiRollBar) GetStiffness() float64 {
	return d.stiffness
}

// SetStiffness sets the anti-roll bar coupling stiffness in newtons per meter.
func (d *AntiRollBar) SetStiffness(stiffness float64) {
	d.stiffness = stiffness
}

// Compute applies anti-roll coupling to the front and rear axles when stiffness is positive.
func (d *AntiRollBar) Compute() {
	if d.stiffness <= 0 {
		return
	}
	// Apply Anti-Roll Bar coupling explicitly by axle (left vs right)
	d.applyAntiRollAxle(true)  // Front axle
	d.applyAntiRollAxle(false) // Rear axle
}

// applyAntiRollAxle applies anti-roll coupling to the selected front or rear axle.
// The isFront flag selects front wheels when true and rear wheels when false.
func (d *AntiRollBar) applyAntiRollAxle(isFront bool) {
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
			d.applyAntiRollPair(wL, wR)
			return
		}
	}
}

// applyAntiRollPair applies anti-roll coupling forces between paired wheels based on suspension travel difference.
// It skips processing when neither wheel is in contact.
func (d *AntiRollBar) applyAntiRollPair(wL, wR *Wheel) {
	if !wL.inContact && !wR.inContact {
		return
	}
	travelL := 1.0
	if wL.inContact {
		travelL = wL.suspension.GetTravelRatio()
	}
	travelR := 1.0
	if wR.inContact {
		travelR = wR.suspension.GetTravelRatio()
	}

	diff := travelL - travelR
	antiRollForce := diff * d.stiffness
	if wL.inContact {
		wL.suspension.AddForce(-antiRollForce)
	}
	if wR.inContact {
		wR.suspension.AddForce(antiRollForce)
	}
}
