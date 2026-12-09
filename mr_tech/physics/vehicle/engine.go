package vehicle

import "math"

const rpmToRadPerSec = (2.0 * math.Pi) / 60.0

// Engine models an autonomous rotational crankshaft with inertia, torque curve, rev limiter,
// engine braking, and dynamic clutch synchronization with the drivetrain.
type Engine struct {
	rpm              float64 // normalized [0.2..1.0]
	omega            float64 // crankshaft angular velocity (rad/s)
	inertia          float64 // crankshaft + flywheel inertia (kg*m^2)
	idleRPM          float64
	redlineRPM       float64
	revLimitRPM      float64
	clutch           float64 // [0..1] clutch engagement
	clutchStiffness  float64 // clutch coupling torque per rad/s slip (N*m/(rad/s))
	engineBrakeCoeff float64 // internal pumping/friction drag (N*m/(rad/s))
}

// NewEngine creates a new Engine with default idle/redline bounds (800..7000 RPM) and rotational inertia.
func NewEngine() *Engine {
	idle := 800.0
	return &Engine{
		rpm:              0.2,
		omega:            idle * rpmToRadPerSec,
		inertia:          0.28,
		idleRPM:          idle,
		redlineRPM:       7000.0,
		revLimitRPM:      6850.0,
		clutch:           1.0,
		clutchStiffness:  18.0,
		engineBrakeCoeff: 0.12,
	}
}

// GetRPM returns the normalized engine RPM in the range [0.2..1.0].
func (e *Engine) GetRPM() float64 {
	return e.rpm
}

// GetPhysicalRPM returns the engine rotational speed in RPM.
func (e *Engine) GetPhysicalRPM() float64 {
	return e.omega / rpmToRadPerSec
}

// GetClutch returns the current clutch engagement factor [0..1].
func (e *Engine) GetClutch() float64 {
	return e.clutch
}

// SetRPM sets the engine's normalized RPM value, clamped to [0.2..1.0], and syncs omega.
func (e *Engine) SetRPM(rpm float64) {
	if rpm < 0.2 {
		rpm = 0.2
	} else if rpm > 1.0 {
		rpm = 1.0
	}
	e.rpm = rpm
	physRPM := e.idleRPM + ((rpm-0.2)/0.8)*(e.redlineRPM-e.idleRPM)
	e.omega = physRPM * rpmToRadPerSec
}

// Step integrates the crankshaft rotational dynamics against drivetrain speed through the clutch.
func (e *Engine) Step(dt, inGearRatio, throttleAbs, wheelOmega, totalGearRatio float64, inNeutral bool) {
	idleOmega := e.idleRPM * rpmToRadPerSec
	redlineOmega := e.redlineRPM * rpmToRadPerSec
	revLimitOmega := e.revLimitRPM * rpmToRadPerSec

	if inNeutral {
		e.clutch = 0.0
	} else if inGearRatio < 0.15 {
		e.clutch = 0.85 + 0.15*(inGearRatio/0.15)
	} else {
		e.clutch = 1.0
	}

	if dt > 0.0 && e.inertia > 0.0 {
		// Combustion torque (cut at rev limiter)
		combTorque := 0.0
		if e.omega < revLimitOmega {
			combTorque = throttleAbs * 350.0 * e.TorqueFactor(e.rpm)
		}
		// Internal engine braking / pumping drag above idle
		dragTorque := -e.engineBrakeCoeff * math.Max(0.0, e.omega-idleOmega)

		// Clutch coupling torque toward drivetrain synchronous speed
		clutchTorque := 0.0
		drivetrainOmega := math.Abs(wheelOmega * totalGearRatio)
		if !inNeutral && e.clutch > 0.0 {
			clutchTorque = e.clutchStiffness * e.clutch * (drivetrainOmega - e.omega)
		}

		// Semi-implicit integration of crankshaft omega
		damping := e.engineBrakeCoeff
		if !inNeutral {
			damping += e.clutchStiffness * e.clutch
		}
		effInertia := e.inertia + damping*dt
		e.omega += ((combTorque + dragTorque + clutchTorque) / effInertia) * dt
		if e.omega < idleOmega {
			e.omega = idleOmega
		} else if e.omega > redlineOmega {
			e.omega = redlineOmega
		}
		physRPM := e.omega / rpmToRadPerSec
		e.rpm = 0.2 + 0.8*((physRPM-e.idleRPM)/(e.redlineRPM-e.idleRPM))
		if e.rpm < 0.2 {
			e.rpm = 0.2
		} else if e.rpm > 1.0 {
			e.rpm = 1.0
		}
		return
	}

	e.Update(inGearRatio, throttleAbs, inNeutral)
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
		e.clutch = 0.85 + 0.15*(inGearRatio/0.15)
		launchRPM := 0.25 + 0.20*throttleAbs*(1.0-e.clutch)
		e.SetRPM(math.Max(launchRPM, 0.30+0.70*inGearRatio))
		return
	}
	e.clutch = 1.0
	e.SetRPM(0.30 + 0.70*inGearRatio)
}

// TorqueFactor evaluates the engine torque curve multiplier [0.72..1.00] from normalized RPM.
func (e *Engine) TorqueFactor(normRPM float64) float64 {
	// Normalize [0.2..1.0] -> [0..1], peaking around 0.65 (mid-high RPM)
	u := (normRPM - 0.2) / 0.8
	if u < 0.0 {
		u = 0.0
	} else if u > 1.0 {
		u = 1.0
	}
	// Smooth bell-shaped curve: 0.84 at idle, 1.00 at u=0.65, 0.95 at redline
	diff := u - 0.65
	return 1.0 - 0.38*diff*diff
}
