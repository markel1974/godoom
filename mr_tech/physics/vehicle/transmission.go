package vehicle

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

// reverseEngageSpeed is the backward speed threshold that keeps automatic shifting in reverse.
//const reverseEngageSpeed = 2.0
//const reverseTorqueRatio = 0.65

// Transmission manages vehicle gearing, final drive ratio, and engine crankshaft synchronization.
type Transmission struct {
	engine             *Engine
	currentGear        int // -1 = reverse, 0 = neutral, 1..X = forward gears
	auto               bool
	gearTopFractions   []float64
	gearTorqueMults    []float64
	gearRatios         []float64 // Kinematic gear ratios (index 0..N-1 for forward gears)
	reverseRatio       float64
	finalDrive         float64
	shiftCooldown      float64 // Minimum hysteresis time (s) between automatic gear shifts
	shiftTimer         float64 // Remaining clutch-cut duration (s) during an active gear shift
	dt                 float64 // Configured integration step (s); falls back to 1/GetFps()
	reverseEngageSpeed float64
	reverseTorqueRatio float64
}

// NewTransmission creates a transmission linked to engine, initialized in neutral automatic mode.
func NewTransmission(engine *Engine, gearTopFractions []float64, gearTorqueMults []float64, gearRatios []float64, reverseRatio, finalDrive, reverseEngageSpeed, reverseTorqueRatio float64) *Transmission {
	if len(gearTopFractions) == 0 {
		panic("gearTopFractions must not be empty")
	}
	if len(gearTorqueMults) != len(gearTopFractions) || len(gearRatios) != len(gearTopFractions) {
		panic("gearTopFractions, gearTorqueMults gearRatios and must have the same length")
	}
	return &Transmission{
		gearTopFractions:   gearTopFractions,
		gearTorqueMults:    gearTorqueMults,
		gearRatios:         gearRatios,
		reverseRatio:       reverseRatio,
		reverseEngageSpeed: reverseEngageSpeed,
		reverseTorqueRatio: reverseTorqueRatio,
		finalDrive:         finalDrive,
		engine:             engine,
		currentGear:        0,
		auto:               true,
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

// Mount associates the transmission with the given rigid body entity.
func (t *Transmission) Mount(_ *rigid_body.Entity) {
}

// SetAuto enables or disables automatic gear selection.
func (t *Transmission) SetAuto(a bool) {
	t.auto = a
}

// GetGear returns the current gear: -1 for reverse, 0 for neutral, or a positive forward gear.
func (t *Transmission) GetGear() int {
	return t.currentGear
}

// GetReverseEngageSpeed returns the speed threshold below which reverse gear may engage.
func (t *Transmission) GetReverseEngageSpeed() float64 {
	return t.reverseEngageSpeed
}

// GetReverseTorqueRatio returns the torque multiplier applied when reverse gear is engaged.
func (t *Transmission) GetReverseTorqueRatio() float64 {
	return t.reverseTorqueRatio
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
	fwdNorm := math.Min(1.0, math.Max(0.0, forwardSpeed)/refMaxSpeed)

	if driveInput < 0.0 || (driveInput == 0.0 && forwardSpeed < -t.reverseEngageSpeed) {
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

	if t.shiftTimer > 0.0 {
		t.shiftTimer -= dt
		if t.shiftTimer < 0.0 {
			t.shiftTimer = 0.0
		}
	}

	maxGear := len(t.gearTopFractions)
	if t.currentGear <= 0 {
		// Entering forward drive from neutral or reverse: match forward speed to initial gear
		gearIdx := maxGear - 1
		for g := range t.gearTopFractions {
			if fwdNorm <= t.gearTopFractions[g] {
				gearIdx = g
				break
			}
		}
		t.currentGear = gearIdx + 1
	} else if t.shiftCooldown <= 0.0 {
		throttleAbs := math.Abs(driveInput)
		// Load-adaptive RPM shift thresholds with hysteresis + kickdown at high throttle
		upshiftRPM := 0.58 + 0.27*throttleAbs
		downshiftRPM := 0.36 + 0.16*throttleAbs
		if throttleAbs > 0.80 {
			downshiftRPM += 0.10
		}
		curRPM := t.engine.GetRPM()
		curTopFrac := t.gearTopFractions[t.currentGear-1]

		if t.currentGear < maxGear && ((curRPM >= upshiftRPM && fwdNorm >= curTopFrac*0.45) || fwdNorm > curTopFrac*1.02) {
			t.currentGear++
			t.shiftCooldown = 0.25
			t.shiftTimer = 0.12
		} else if t.currentGear > 1 {
			prevTopFrac := t.gearTopFractions[t.currentGear-2]
			if (curRPM <= downshiftRPM && fwdNorm < prevTopFrac*0.95) || fwdNorm < prevTopFrac*0.72 {
				t.currentGear--
				t.shiftCooldown = 0.25
				t.shiftTimer = 0.10
			}
		}
	}

	gearIdx := t.currentGear - 1
	prevFrac := 0.0
	if gearIdx > 0 {
		prevFrac = t.gearTopFractions[gearIdx-1]
	}
	span := math.Max(0.05, t.gearTopFractions[gearIdx]-prevFrac)
	inGear := math.Max(0.0, math.Min(1.0, (fwdNorm-prevFrac)/span))
	totalRatio := t.GetTotalGearRatio()
	shiftCut := t.shiftTimer > 0.0
	crankT := t.engine.Step(dt, inGear, driveInput, peakEngineTorque, wheelOmega, totalRatio, shiftCut)
	if shiftCut {
		// Brief torque dip during gear synchronization so upshifts/downshifts are clearly felt
		return crankT * 0.15, totalRatio
	}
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

// SetDt configures the time step (s) used by Compute when no explicit dt is passed.
func (t *Transmission) SetDt(dt float64) {
	if dt > 0.0 {
		t.dt = dt
	}
}

/*
// Compute returns the drive axle torque using the configured dt (or rigid_body.GetFps()) and peakEngineTorque.
func (t *Transmission) Compute(driveInput, forwardSpeed, maxSpeed float64) float64 {
	dt := t.dt
	if dt <= 0.0 {
		if fps := rigid_body.GetFps(); fps > 0 {
			dt = 1.0 / float64(fps)
		} else {
			dt = 1.0 / 60.0
		}
	}
	return t.Compute(dt, driveInput, forwardSpeed, 0.0, maxSpeed)
}

*/

// Compute integrates engine/drivetrain dynamics by dt using peakEngineTorque at the crankshaft
// and returns the physical axle torque (N*m) multiplied by active gear ratio * final drive.
func (t *Transmission) Compute(dt, driveInput, forwardSpeed, avgWheelOmega, avgWheelSpeed, maxSpeed float64) float64 {
	if dt > 0.0 {
		t.dt = dt
	}
	peakEngineTorque := t.engine.GetMaxTorque()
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
		crankTorque, totalRatio = t.autoMode(dt, limitedInput, peakEngineTorque, forwardSpeed, avgWheelOmega, refMaxSpeed)
	} else {
		crankTorque, totalRatio = t.manualMode(dt, limitedInput, peakEngineTorque, forwardSpeed, avgWheelOmega, maxSpeed, refMaxSpeed)
	}
	axleTorque := crankTorque * totalRatio
	if maxSpeed > 0.0 && axleTorque > 0.0 {
		if avgWheelSpeed >= maxSpeed*0.95 {
			axleTorque = 0.0
		}
	}
	return axleTorque
}
