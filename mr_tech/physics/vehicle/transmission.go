package vehicle

import "math"

var (
	gearTopFractions = [5]float64{0.22, 0.44, 0.68, 0.86, 1.00}
	gearTorqueMults  = [5]float64{1.00, 0.95, 0.90, 0.85, 0.80}
)

type Transmission struct {
	engine      *Engine
	currentGear int // -1 = reverse, 0 = neutral, 1..5 = forward gears
}

func NewTransmission(engine *Engine) *Transmission {
	return &Transmission{
		engine:      engine,
		currentGear: 0,
	}
}

func (t *Transmission) Compute(driveInput float64, forwardSpeed float64, maxSpeed float64) float64 {
	const reverseEngageSpeed = 2.0
	refMaxSpeed := maxSpeed
	if refMaxSpeed <= 0.0 {
		refMaxSpeed = 500.0
	}
	absFwd := math.Abs(forwardSpeed)
	speedNorm := math.Min(1.0, absFwd/refMaxSpeed)

	// Simulated 5-speed automatic gearbox + RPM torque curve
	gearMult := 1.0
	if driveInput < 0.0 || forwardSpeed < -reverseEngageSpeed {
		t.currentGear = -1
		revMax := refMaxSpeed * 0.45
		revRatio := math.Min(1.0, math.Max(0.0, -forwardSpeed)/revMax)
		t.engine.SetRPM(0.25 + 0.75*revRatio)
	} else if absFwd < 0.5 && driveInput == 0.0 {
		t.currentGear = 0
		t.engine.SetRPM(0.2)
	} else {
		gearIdx := 4
		prevFrac := 0.0
		for g := range gearTopFractions {
			if speedNorm <= gearTopFractions[g] {
				gearIdx = g
				break
			}
			prevFrac = gearTopFractions[g]
		}
		t.currentGear = gearIdx + 1
		span := math.Max(0.05, gearTopFractions[gearIdx]-prevFrac)
		inGear := math.Max(0.0, math.Min(1.0, (speedNorm-prevFrac)/span))
		t.engine.SetRPM(0.30 + 0.70*inGear)
		// Peak torque in mid-high RPM band (0.85..1.00x) multiplied by gear ratio
		rpmCurve := 0.85 + 0.15*math.Sin(inGear*math.Pi)
		gearMult = gearTorqueMults[gearIdx] * rpmCurve
	}

	if maxSpeed > 0.0 && driveInput != 0.0 {
		if driveInput > 0.0 {
			if forwardSpeed >= maxSpeed {
				driveInput = 0.0
			} else if forwardSpeed > 0.0 {
				r := forwardSpeed / maxSpeed
				driveInput *= (1.0 - r*r) * gearMult
			} else {
				driveInput *= gearMult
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
		driveInput *= gearMult
	}
	return driveInput
}

func (t *Transmission) GetGear() int {
	return t.currentGear
}
