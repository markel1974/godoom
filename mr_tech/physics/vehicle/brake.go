package vehicle

import "math"

// Brake models axle-specific braking behavior, including torque distribution,
// rear-only handbrake locking, and toggleable ABS/EBD modulation.
type Brake struct {
	hasHandbrake     bool
	brakeTorque      float64 // Requested braking torque in N*m
	effectiveTorque  float64 // Modulated braking torque after ABS/EBD in N*m
	handbrakeEngaged bool    // handbrakeEngaged lock
	absEnabled       bool    // Anti-lock Braking System switch
	ebdEnabled       bool    // Electronic Brakeforce Distribution switch
	absActive        bool    // True when ABS is actively reducing brake pressure
	targetSlip       float64 // Peak longitudinal braking slip threshold
	brakeBias        float64
	maxBrakeTorque   float64
}

// NewBrake creates a brake configured for a front or rear wheel with ABS/EBD enabled by default.
func NewBrake(hasHandbrake bool, brakeBias, maxBrakeTorque float64) *Brake {
	return &Brake{
		hasHandbrake:   hasHandbrake,
		absEnabled:     true,
		ebdEnabled:     true,
		targetSlip:     0.15,
		brakeBias:      brakeBias,
		maxBrakeTorque: maxBrakeTorque,
	}
}

// SetABSEnabled enables or disables ABS slip modulation for this brake.
func (w *Brake) SetABSEnabled(enabled bool) {
	w.absEnabled = enabled
	if !enabled {
		w.absActive = false
	}
}

// IsABSEnabled reports whether ABS is enabled.
func (w *Brake) IsABSEnabled() bool {
	return w.absEnabled
}

// SetEBDEnabled enables or disables load-based EBD modulation for this brake.
func (w *Brake) SetEBDEnabled(enabled bool) {
	w.ebdEnabled = enabled
}

// IsEBDEnabled reports whether EBD is enabled.
func (w *Brake) IsEBDEnabled() bool {
	return w.ebdEnabled
}

// IsABSActive reports whether ABS intervened during the last modulation step.
func (w *Brake) IsABSActive() bool {
	return w.absActive
}

// GetBrakeTorque returns the requested braking torque in N*m.
func (w *Brake) GetBrakeTorque() float64 {
	return w.brakeTorque
}

// GetEffectiveBrakeTorque returns the last ABS/EBD-modulated braking torque in N*m.
func (w *Brake) GetEffectiveBrakeTorque() float64 {
	return w.effectiveTorque
}

// IsHandbrakeEngaged reports whether the handbrake is engaged for this brake.
func (w *Brake) IsHandbrakeEngaged() bool {
	return w.handbrakeEngaged
}

// Compute applies brake input scaled by maximum torque and brake bias.
// It enables the handbrake only when requested on non-front brakes.
func (w *Brake) Compute(brakeInput float64, handbrakeInput bool) {
	brakeBias := w.GetBrakeBias()
	w.brakeTorque = brakeInput * w.maxBrakeTorque * brakeBias
	w.handbrakeEngaged = handbrakeInput && w.hasHandbrake
	if w.brakeTorque <= 0.0 || w.handbrakeEngaged {
		w.effectiveTorque = w.brakeTorque
		w.absActive = false
	}
}

// Modulate computes the effective wheel brake torque based on longitudinal slip and normal load.
// Handbrake bypasses ABS/EBD so intentional rear lockups remain possible.
func (w *Brake) Modulate(longSlip, vLong, normalLoad, referenceLoad float64) float64 {
	if w.brakeTorque <= 0.0 || w.handbrakeEngaged {
		w.absActive = false
		w.effectiveTorque = w.brakeTorque
		return w.effectiveTorque
	}

	modulated := w.brakeTorque

	// EBD: scale wheel brake torque proportionally to instantaneous vertical tire load
	if w.ebdEnabled && referenceLoad > 1.0 {
		loadRatio := normalLoad / referenceLoad
		if loadRatio < 0.20 {
			loadRatio = 0.20
		} else if loadRatio > 1.35 {
			loadRatio = 1.35
		}
		modulated *= loadRatio
	}

	// ABS: prevent wheel lockup when braking slip exceeds targetSlip above creep speed
	w.absActive = false
	if w.absEnabled {
		if normalLoad <= 1.0 {
			// Airborne wheel: release brake pressure so wheel does not lock in mid-air
			modulated = 0.0
			w.absActive = true
		} else if math.Abs(vLong) > 3.0 {
			// Braking slip is opposite to direction of travel (longSlip < 0 when vLong > 0)
			brakeSlip := longSlip
			if vLong > 0.0 {
				brakeSlip = -longSlip
			}
			if brakeSlip > w.targetSlip {
				excess := brakeSlip - w.targetSlip
				absScale := 1.0 - excess*2.5
				if absScale < 0.15 {
					absScale = 0.15
				}
				modulated *= absScale
				w.absActive = true
			}
		}
	}

	w.effectiveTorque = modulated
	return modulated
}

// GetBrakeBias returns the brake torque distribution bias for this brake.
func (w *Brake) GetBrakeBias() float64 {
	return w.brakeBias
}
