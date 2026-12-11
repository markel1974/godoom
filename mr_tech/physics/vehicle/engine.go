package vehicle

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

const rpmToRadPerSec = (2.0 * math.Pi) / 60.0

const rpmMin = 0.2
const rpmMax = 1.0
const rpmDiff = rpmMax - rpmMin

// Engine models an autonomous rotational crankshaft with inertia, torque curve, rev limiter,
// engine braking, and dynamic clutch torque transmission to the drivetrain.
type Engine struct {
	rpm         float64 // normalized [0.2..1.0]
	omega       float64 // crankshaft angular velocity (rad/s)
	inertia     float64 // crankshaft + flywheel inertia (kg*m^2)
	idleRPM     float64
	redlineRPM  float64
	revLimitRPM float64
	clutch      float64 // [0..1] clutch engagement
	brakeCoeff  float64 // internal pumping/friction drag (N*m/(rad/s))
	maxTorque   float64
}

// NewEngine creates a new Engine with default idle/redline bounds (800..7000 RPM) and rotational inertia.
func NewEngine(idleRPM, redlineRPM, revLimitRPM, brakeCoeff, inertia, maxTorque float64) *Engine {
	return &Engine{
		omega:       idleRPM * rpmToRadPerSec,
		idleRPM:     idleRPM,
		inertia:     inertia,
		redlineRPM:  redlineRPM,
		revLimitRPM: revLimitRPM,
		brakeCoeff:  brakeCoeff,
		maxTorque:   maxTorque,
		rpm:         rpmMin,
		clutch:      1.0,
	}
}

// Mount associates the engine with the given rigid body entity.
func (e *Engine) Mount(_ *rigid_body.Entity) {
}

// GetRPM returns the normalized engine RPM in the range [0.2..1.0].
func (e *Engine) GetRPM() float64 {
	return e.rpm
}

// GetMaxTorque returns the engine's configured maximum crankshaft torque in N*m.
func (e *Engine) GetMaxTorque() float64 {
	return e.maxTorque
}

// SetMaxTorque sets the engine's configured maximum crankshaft torque in N*m.
func (e *Engine) SetMaxTorque(t float64) {
	e.maxTorque = t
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
	if rpm < rpmMin {
		rpm = rpmMin
	} else if rpm > rpmMax {
		rpm = rpmMax
	}
	e.rpm = rpm
	physRPM := e.idleRPM + ((rpm-rpmMin)/rpmDiff)*(e.redlineRPM-e.idleRPM)
	e.omega = physRPM * rpmToRadPerSec
}

// Step integrates the crankshaft rotational dynamics against drivetrain speed through the clutch
// and returns the instantaneous crankshaft torque (N*m) transmitted to the gearbox.
func (e *Engine) Step(dt, inGearRatio, throttleInput, peakCrankTorque, wheelOmega, totalGearRatio float64, inNeutral bool) float64 {
	idleOmega := e.idleRPM * rpmToRadPerSec
	redlineOmega := e.redlineRPM * rpmToRadPerSec
	revLimitOmega := e.revLimitRPM * rpmToRadPerSec
	throttleAbs := math.Abs(throttleInput)

	if inNeutral {
		e.clutch = 0.0
	} else {
		drivetrainOmegaCheck := math.Abs(wheelOmega * totalGearRatio)
		if drivetrainOmegaCheck < idleOmega*0.85 && inGearRatio < 0.15 {
			// Progressive launch clutch modulation based on engine speed above idle
			rpmAboveIdle := math.Max(0.0, (e.omega-idleOmega)/(redlineOmega-idleOmega))
			e.clutch = math.Min(1.0, 0.35+0.65*math.Min(1.0, rpmAboveIdle*3.5))
		} else {
			e.clutch = 1.0
		}
	}

	if dt <= 0.0 || e.inertia <= 0.0 {
		e.Update(inGearRatio, throttleAbs, inNeutral)
		if inNeutral {
			return 0.0
		}
		return throttleInput * peakCrankTorque * e.TorqueFactor(e.rpm) * e.clutch
	}

	// Scale crankshaft inertia proportionally to engine torque scale
	// so both meter-scale (~300 Nm) and arcade configs rev smoothly without 1-frame redline stutter.
	effCrankInertia := math.Max(e.inertia, peakCrankTorque*0.00025)

	// Smooth proportional rev-limiter taper between revLimitOmega and redlineOmega (never cuts to 0)
	revFactor := 1.0
	if e.omega > revLimitOmega && redlineOmega > revLimitOmega {
		revFactor = (redlineOmega - e.omega) / (redlineOmega - revLimitOmega)
		if revFactor < 0.35 {
			revFactor = 0.35
		}
	}
	combMag := throttleAbs * peakCrankTorque * e.TorqueFactor(e.rpm) * revFactor
	drivetrainOmega := math.Abs(wheelOmega * totalGearRatio)
	// Internal engine braking / pumping drag above idle (includes overrun speed when coasting)
	effEngineOmega := math.Max(e.omega, drivetrainOmega)
	dragMag := e.brakeCoeff * (effCrankInertia / e.inertia) * math.Max(0.0, effEngineOmega-idleOmega)
	clutchLoadTorque := 0.0
	clutchSlope := 0.0
	if !inNeutral && e.clutch > 0.0 {
		// Dry-friction clutch torque-capacity model: T_clutch = T_cap * tanh(slip / slipRef)
		const slipRefOmega = 18.0
		slipOmega := e.omega - drivetrainOmega
		clutchCapacity := math.Max(peakCrankTorque, 100.0) * e.clutch
		if slipOmega < 0.0 {
			clutchCapacity *= 0.45
		}
		tanhVal := math.Tanh(slipOmega / slipRefOmega)
		clutchLoadTorque = clutchCapacity * tanhVal
		clutchSlope = (clutchCapacity / slipRefOmega) * (1.0 - tanhVal*tanhVal)
	}

	// Integrate crankshaft omega semi-implicitly: I * d(omega)/dt = combMag - dragMag - clutchLoadTorque
	damping := e.brakeCoeff*(effCrankInertia/e.inertia) + clutchSlope
	effInertia := effCrankInertia + damping*dt
	e.omega += ((combMag - dragMag - clutchLoadTorque) / effInertia) * dt
	if e.omega < idleOmega {
		e.omega = idleOmega
	} else if e.omega > redlineOmega {
		e.omega = redlineOmega
	}

	physRPM := e.omega / rpmToRadPerSec
	e.rpm = rpmMin + (rpmDiff * ((physRPM - e.idleRPM) / (e.redlineRPM - e.idleRPM)))
	if e.rpm < rpmMin {
		e.rpm = rpmMin
	} else if e.rpm > rpmMax {
		e.rpm = rpmMax
	}

	if inNeutral || e.clutch <= 0.0 {
		return 0.0
	}

	// Energy-consistent coupling: torque delivered to gearbox equals the clutch reaction torque
	// computed on the crankshaft (T_clutch_gearbox = -T_clutch_engine), including overrun engine braking.
	if throttleInput == 0.0 {
		// Disengage overrun braking near standstill so coasting never reverses the vehicle;
		// cap overrun braking by engine internal drag (never exceeds ~1% of peak torque).
		if math.Abs(wheelOmega) <= 8.0 || clutchLoadTorque >= 0.0 {
			return 0.0
		}
		ramp := math.Min(1.0, (math.Abs(wheelOmega)-8.0)/20.0)
		overrun := math.Min(-clutchLoadTorque, math.Min(dragMag, peakCrankTorque*0.025))
		sign := 1.0
		if wheelOmega < 0.0 {
			sign = -1.0
		}
		return -sign * overrun * ramp
	}
	sign := 1.0
	if throttleInput < 0.0 {
		sign = -1.0
	}
	// When throttle is applied, drivetrain receives clutch reaction torque (or combustion torque
	// if wheelspin momentarily pushes drivetrainOmega slightly past crankshaft omega).
	delivered := clutchLoadTorque
	if delivered < combMag*e.clutch {
		delivered = combMag * e.clutch
	}
	return sign * delivered
}

// Update updates normalized RPM and clutch engagement from the drivetrain speed ratio in the current gear.
func (e *Engine) Update(inGearRatio, throttleAbs float64, inNeutral bool) {
	if inNeutral {
		e.clutch = 0.0
		e.SetRPM(rpmMin + 0.6*throttleAbs)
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

// TorqueFactor evaluates the engine torque curve multiplier [0.84..1.00] from normalized RPM.
func (e *Engine) TorqueFactor(normRPM float64) float64 {
	// Normalize [0.2..1.0] -> [0..1], peaking around 0.65 (mid-high RPM)
	u := (normRPM - rpmMin) / rpmDiff
	if u < 0.0 {
		u = 0.0
	} else if u > rpmMax {
		u = rpmMax
	}
	// Smooth bell-shaped curve: 0.90 at idle, 1.00 at u=0.65, 0.97 at redline
	diff := u - 0.65
	return rpmMax - 0.24*diff*diff
}
