package vehicle

import "math"

// reverseEngageSpeed is the backward speed threshold that keeps automatic shifting in reverse.
const reverseEngageSpeed = 2.0

// Transmission manages vehicle gearing, final drive ratio, and engine crankshaft synchronization.
type Transmission struct {
	engine           *Engine
	currentGear      int // -1 = reverse, 0 = neutral, 1..X = forward gears
	auto             bool
	gearTopFractions []float64
	gearTorqueMults  []float64
	gearRatios       []float64 // Kinematic gear ratios (index 0..N-1 for forward gears)
	reverseRatio     float64
	finalDrive       float64
}

// NewTransmission creates a transmission linked to engine, initialized in neutral automatic mode.
func NewTransmission(engine *Engine, gearTopFractions []float64, gearTorqueMults []float64) *Transmission {
	if len(gearTopFractions) == 0 {
		panic("gearTopFractions must not be empty")
	}
	if len(gearTorqueMults) != len(gearTopFractions) {
		panic("gearTopFractions and gearTorqueMults must have the same length")
	}
	return &Transmission{
		gearTopFractions: gearTopFractions,
		gearTorqueMults:  gearTorqueMults,
		gearRatios:       []float64{3.40, 2.15, 1.50, 1.12, 0.88},
		reverseRatio:     3.20,
		finalDrive:       3.55,
		engine:           engine,
		currentGear:      0,
		auto:             true,
	}
}

// GetTotalGearRatio returns the kinematic ratio (gear * finalDrive) for the active gear.
func (t *Transmission) GetTotalGearRatio() float64 {
	if t.currentGear == 0 {
		return 0.0
	}
	if t.currentGear < 0 {
		return t.reverseRatio * t.finalDrive
	}
	idx := t.currentGear - 1
	if idx >= len(t.gearRatios) {
		idx = len(t.gearRatios) - 1
	}
	return t.gearRatios[idx] * t.finalDrive
}

// SetAuto enables or disables automatic gear selection.
func (t *Transmission) SetAuto(a bool) {
	t.auto = a
}

// GetGear returns the current gear: -1 for reverse, 0 for neutral, or a positive forward gear.
func (t *Transmission) GetGear() int {
	return t.currentGear
}

// SetGear sets the transmission's current gear, clamped to [-1, len(gearTopFractions)].
func (t *Transmission) SetGear(gear int) {
	if gear < -1 {
		gear = -1
	} else if maxGear := len(t.gearTopFractions); gear > maxGear {
		gear = maxGear
	}
	t.currentGear = gear
}

// autoMode selects the appropriate gear, updates engine crankshaft dynamics, and returns the forward torque multiplier.
func (t *Transmission) autoMode(dt, driveInput, forwardSpeed, wheelOmega, refMaxSpeed float64) float64 {
	gearMultiply := 1.0
	absFwd := math.Abs(forwardSpeed)
	speedNorm := math.Min(1.0, absFwd/refMaxSpeed)

	if driveInput < 0.0 || forwardSpeed < -reverseEngageSpeed {
		t.currentGear = -1
		revMax := refMaxSpeed * 0.45
		revRatio := math.Min(1.0, math.Max(0.0, -forwardSpeed)/revMax)
		t.engine.Step(dt, revRatio, math.Abs(driveInput), wheelOmega, t.GetTotalGearRatio(), false)
	} else if absFwd < 0.5 && driveInput == 0.0 {
		t.currentGear = 0
		t.engine.Step(dt, 0.0, 0.0, wheelOmega, 0.0, true)
	} else {
		gearIdx := len(t.gearTopFractions) - 1
		prevFrac := 0.0
		for g := range t.gearTopFractions {
			if speedNorm <= t.gearTopFractions[g] {
				gearIdx = g
				break
			}
			prevFrac = t.gearTopFractions[g]
		}
		t.currentGear = gearIdx + 1
		span := math.Max(0.05, t.gearTopFractions[gearIdx]-prevFrac)
		inGear := math.Max(0.0, math.Min(1.0, (speedNorm-prevFrac)/span))
		t.engine.Step(dt, inGear, math.Abs(driveInput), wheelOmega, t.GetTotalGearRatio(), false)
		rpmCurve := t.engine.TorqueFactor(t.engine.GetRPM())
		gearMultiply = t.gearTorqueMults[gearIdx] * rpmCurve
	}
	return gearMultiply
}

// manualMode applies the manually selected gear (-1=reverse, 0=neutral, 1..N=forward),
// updates engine dynamics, and enforces per-gear torque and rev-limiter speed caps.
func (t *Transmission) manualMode(dt, driveInput, forwardSpeed, wheelOmega, maxSpeed, refMaxSpeed float64) (float64, float64) {
	if t.currentGear == 0 {
		t.engine.Step(dt, 0.0, math.Abs(driveInput), wheelOmega, 0.0, true)
		return 0.0, 1.0
	}
	if t.currentGear < 0 {
		revMax := refMaxSpeed * 0.45
		revRatio := math.Min(1.0, math.Max(0.0, -forwardSpeed)/revMax)
		t.engine.Step(dt, revRatio, math.Abs(driveInput), wheelOmega, t.GetTotalGearRatio(), false)
		if driveInput > 0.0 {
			driveInput = -driveInput * 0.65
		}
		return driveInput, 1.0
	}
	if len(t.gearTopFractions) == 0 || len(t.gearTorqueMults) == 0 {
		return driveInput, 1.0
	}

	gearIdx := t.currentGear - 1
	if gearIdx >= len(t.gearTopFractions) {
		gearIdx = len(t.gearTopFractions) - 1
	}
	prevFrac := 0.0
	if gearIdx > 0 {
		prevFrac = t.gearTopFractions[gearIdx-1]
	}
	topFrac := t.gearTopFractions[gearIdx]
	speedNorm := math.Min(1.0, math.Max(0.0, forwardSpeed)/refMaxSpeed)
	span := math.Max(0.05, topFrac-prevFrac)
	inGear := math.Max(0.0, math.Min(1.0, (speedNorm-prevFrac)/span))
	t.engine.Step(dt, inGear, math.Abs(driveInput), wheelOmega, t.GetTotalGearRatio(), false)

	rpmCurve := t.engine.TorqueFactor(t.engine.GetRPM())
	gearMultiply := t.gearTorqueMults[gearIdx] * rpmCurve
	if maxSpeed > 0.0 && driveInput > 0.0 && forwardSpeed >= refMaxSpeed*topFrac {
		driveInput = 0.0
	}
	return driveInput, gearMultiply
}

// Compute returns the drive input adjusted for automatic or manual gearing using a default 60 Hz step.
func (t *Transmission) Compute(driveInput, forwardSpeed, maxSpeed float64) float64 {
	return t.ComputeWithDt(1.0/60.0, driveInput, forwardSpeed, 0.0, maxSpeed)
}

// ComputeWithDt integrates engine/drivetrain dynamics by dt and returns the speed-limited drive torque factor.
func (t *Transmission) ComputeWithDt(dt, driveInput, forwardSpeed, wheelOmega, maxSpeed float64) float64 {
	refMaxSpeed := maxSpeed
	if refMaxSpeed <= 0.0 {
		refMaxSpeed = 500.0
	}

	gearMultiply := 1.0
	if t.auto {
		gearMultiply = t.autoMode(dt, driveInput, forwardSpeed, wheelOmega, refMaxSpeed)
	} else {
		driveInput, gearMultiply = t.manualMode(dt, driveInput, forwardSpeed, wheelOmega, maxSpeed, refMaxSpeed)
	}

	if maxSpeed > 0.0 && driveInput != 0.0 {
		if driveInput > 0.0 {
			if forwardSpeed >= maxSpeed*0.92 {
				driveInput = 0.0
			} else if forwardSpeed > 0.0 {
				r := forwardSpeed / (maxSpeed * 0.92)
				driveInput *= (1.0 - r*r) * gearMultiply
			} else {
				driveInput *= gearMultiply
			}
		} else {
			revMax := maxSpeed * 0.45
			if -forwardSpeed >= revMax {
				driveInput = 0.0
			} else if forwardSpeed < 0.0 {
				r := (-forwardSpeed) / revMax
				driveInput *= 1.0 - r*r
			}
		}
	} else if driveInput > 0.0 {
		driveInput *= gearMultiply
	}
	return driveInput
}
