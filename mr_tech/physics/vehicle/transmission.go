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
	shiftCooldown    float64 // Minimum hysteresis time (s) between automatic gear shifts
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
		reverseRatio:     3.45,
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

// autoMode selects the appropriate gear, integrates engine crankshaft dynamics, and returns the crankshaft torque and active ratio.
func (t *Transmission) autoMode(dt, driveInput, peakEngineTorque, forwardSpeed, wheelOmega, refMaxSpeed float64) (float64, float64) {
	absFwd := math.Abs(forwardSpeed)
	speedNorm := math.Min(1.0, absFwd/refMaxSpeed)

	if driveInput < 0.0 || forwardSpeed < -reverseEngageSpeed {
		t.currentGear = -1
		revMax := refMaxSpeed * 0.45
		revRatio := math.Min(1.0, math.Max(0.0, -forwardSpeed)/revMax)
		totalRatio := t.GetTotalGearRatio()
		crankT := t.engine.Step(dt, revRatio, driveInput, peakEngineTorque, wheelOmega, totalRatio, false)
		return crankT, totalRatio
	}
	if absFwd < 0.5 && driveInput == 0.0 {
		t.currentGear = 0
		t.engine.Step(dt, 0.0, 0.0, peakEngineTorque, wheelOmega, 0.0, true)
		return 0.0, 0.0
	}

	if t.shiftCooldown > 0.0 {
		t.shiftCooldown -= dt
		if t.shiftCooldown < 0.0 {
			t.shiftCooldown = 0.0
		}
	}

	maxGear := len(t.gearTopFractions)
	if t.currentGear <= 0 {
		// Entering forward drive from neutral or reverse: match speed to initial gear
		gearIdx := maxGear - 1
		for g := range t.gearTopFractions {
			if speedNorm <= t.gearTopFractions[g] {
				gearIdx = g
				break
			}
		}
		t.currentGear = gearIdx + 1
	} else if t.shiftCooldown <= 0.0 {
		throttleAbs := math.Abs(driveInput)
		// Load-adaptive RPM shift thresholds with hysteresis + kickdown at high throttle
		upshiftRPM := 0.62 + 0.30*throttleAbs
		downshiftRPM := 0.36 + 0.16*throttleAbs
		if throttleAbs > 0.80 {
			downshiftRPM += 0.10
		}
		curRPM := t.engine.GetRPM()
		curTopFrac := t.gearTopFractions[t.currentGear-1]

		if t.currentGear < maxGear && (curRPM >= upshiftRPM && speedNorm >= curTopFrac*0.70 || speedNorm > curTopFrac*1.05) {
			t.currentGear++
			t.shiftCooldown = 0.15
		} else if t.currentGear > 1 {
			prevTopFrac := t.gearTopFractions[t.currentGear-2]
			if (curRPM <= downshiftRPM && speedNorm < prevTopFrac*0.95) || speedNorm < prevTopFrac*0.72 {
				t.currentGear--
				t.shiftCooldown = 0.15
			}
		}
	}

	gearIdx := t.currentGear - 1
	prevFrac := 0.0
	if gearIdx > 0 {
		prevFrac = t.gearTopFractions[gearIdx-1]
	}
	span := math.Max(0.05, t.gearTopFractions[gearIdx]-prevFrac)
	inGear := math.Max(0.0, math.Min(1.0, (speedNorm-prevFrac)/span))
	totalRatio := t.GetTotalGearRatio()
	crankT := t.engine.Step(dt, inGear, driveInput, peakEngineTorque, wheelOmega, totalRatio, false)
	return crankT, totalRatio
}

// manualMode applies the manually selected gear (-1=reverse, 0=neutral, 1..N=forward),
// integrates engine crankshaft dynamics, and returns crankshaft torque and active ratio.
func (t *Transmission) manualMode(dt, driveInput, peakEngineTorque, forwardSpeed, wheelOmega, maxSpeed, refMaxSpeed float64) (float64, float64) {
	if t.currentGear == 0 {
		t.engine.Step(dt, 0.0, driveInput, peakEngineTorque, wheelOmega, 0.0, true)
		return 0.0, 0.0
	}
	if t.currentGear < 0 {
		revMax := refMaxSpeed * 0.45
		revRatio := math.Min(1.0, math.Max(0.0, -forwardSpeed)/revMax)
		if driveInput > 0.0 {
			driveInput = -driveInput * 0.65
		}
		totalRatio := t.GetTotalGearRatio()
		crankT := t.engine.Step(dt, revRatio, driveInput, peakEngineTorque, wheelOmega, totalRatio, false)
		return crankT, totalRatio
	}
	if len(t.gearTopFractions) == 0 {
		return driveInput * peakEngineTorque, t.gearRatios[0] * t.finalDrive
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
	if maxSpeed > 0.0 && driveInput > 0.0 && forwardSpeed >= refMaxSpeed*topFrac {
		driveInput = 0.0
	}
	totalRatio := t.GetTotalGearRatio()
	crankT := t.engine.Step(dt, inGear, driveInput, peakEngineTorque, wheelOmega, totalRatio, false)
	return crankT, totalRatio
}

// Compute returns the normalized drive factor for automatic or manual gearing using a default 60 Hz step.
func (t *Transmission) Compute(driveInput, forwardSpeed, maxSpeed float64) float64 {
	return t.ComputeAxleTorque(1.0/60.0, driveInput, 1.0, forwardSpeed, 0.0, maxSpeed)
}

// ComputeAxleTorque integrates engine/drivetrain dynamics by dt using peakEngineTorque at the crankshaft
// and returns the physical axle torque (N*m) multiplied by active gear ratio * final drive.
func (t *Transmission) ComputeAxleTorque(dt, driveInput, peakEngineTorque, forwardSpeed, wheelOmega, maxSpeed float64) float64 {
	refMaxSpeed := maxSpeed
	if refMaxSpeed <= 0.0 {
		refMaxSpeed = 500.0
	}

	limitedInput := driveInput
	if maxSpeed > 0.0 && limitedInput != 0.0 {
		if limitedInput > 0.0 {
			if forwardSpeed >= maxSpeed*0.95 {
				limitedInput = 0.0
			} else if forwardSpeed > 0.0 {
				r := forwardSpeed / (maxSpeed * 0.95)
				limitedInput *= 1.0 - r*r
			}
		} else {
			revMax := maxSpeed * 0.45
			if -forwardSpeed >= revMax {
				limitedInput = 0.0
			} else if forwardSpeed < 0.0 {
				r := (-forwardSpeed) / revMax
				limitedInput *= 1.0 - r*r
			}
		}
	}

	var crankTorque, totalRatio float64
	if t.auto {
		crankTorque, totalRatio = t.autoMode(dt, limitedInput, peakEngineTorque, forwardSpeed, wheelOmega, refMaxSpeed)
	} else {
		crankTorque, totalRatio = t.manualMode(dt, limitedInput, peakEngineTorque, forwardSpeed, wheelOmega, maxSpeed, refMaxSpeed)
	}
	return crankTorque * totalRatio
}
