package vehicle

import "math"

// Engine models vehicle engine RPM, torque curve, and clutch engagement telemetry.
type Engine struct {
	rpm        float64 // normalized [0.2..1.0]
	idleRPM    float64
	redlineRPM float64
	clutch     float64 // [0..1] clutch engagement (0=disengaged/slipping, 1=locked)
}

// NewEngine creates a new Engine with default idle/redline bounds (800..7000 RPM).
func NewEngine() *Engine {
	return &Engine{
		rpm:        0.2,
		idleRPM:    800.0,
		redlineRPM: 7000.0,
		clutch:     1.0,
	}
}

// GetRPM returns the normalized engine RPM in the range [0.2..1.0].
func (e *Engine) GetRPM() float64 {
	return e.rpm
}

// GetPhysicalRPM returns the engine rotational speed in RPM.
func (e *Engine) GetPhysicalRPM() float64 {
	return e.idleRPM + ((e.rpm-0.2)/0.8)*(e.redlineRPM-e.idleRPM)
}

// GetClutch returns the current clutch engagement factor [0..1].
func (e *Engine) GetClutch() float64 {
	return e.clutch
}

// SetRPM sets the engine's normalized RPM value, clamped to [0.2..1.0].
func (e *Engine) SetRPM(rpm float64) {
	if rpm < 0.2 {
		rpm = 0.2
	} else if rpm > 1.0 {
		rpm = 1.0
	}
	e.rpm = rpm
}

// Update updates normalized RPM and clutch engagement from the drivetrain speed ratio in the current gear.
func (e *Engine) Update(inGearRatio, throttleAbs float64, inNeutral bool) {
	if inNeutral {
		e.clutch = 0.0
		e.SetRPM(0.2 + 0.6*throttleAbs)
		return
	}
	if inGearRatio < 0.15 {
		// Launch clutch slip zone: keeps engine in torque band on take-off
		e.clutch = 0.35 + 0.65*(inGearRatio/0.15)
		launchRPM := 0.25 + 0.20*throttleAbs*(1.0-e.clutch)
		e.SetRPM(math.Max(launchRPM, 0.30+0.70*inGearRatio))
		return
	}
	e.clutch = 1.0
	e.SetRPM(0.30 + 0.70*inGearRatio)
}

// TorqueFactor evaluates the engine torque curve multiplier [0.65..1.00] from normalized RPM.
func (e *Engine) TorqueFactor(normRPM float64) float64 {
	// Normalize [0.2..1.0] -> [0..1], peaking around 0.65 (mid-high RPM)
	u := (normRPM - 0.2) / 0.8
	if u < 0.0 {
		u = 0.0
	} else if u > 1.0 {
		u = 1.0
	}
	// Smooth bell-shaped curve: 0.72 at idle, 1.00 at u=0.65, 0.86 at redline
	diff := u - 0.65
	return 1.0 - 0.66*diff*diff
}
