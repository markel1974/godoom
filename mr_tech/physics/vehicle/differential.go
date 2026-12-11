package vehicle

import (
	"math"
)

// clamp01 returns v constrained to the inclusive range [0, 1].
func clamp01(v float64) float64 {
	if v < 0.0 {
		return 0.0
	}
	if v > 1.0 {
		return 1.0
	}
	return v
}

// Differential models a single axle differential with configurable torque bias weight, LSD lock ratio, and anti-roll bar.
type Differential struct {
	bias        float64 // Relative axle torque share weight when multiple axles are driven
	lock        float64 // [0..1] axle lock ratio (0=open, 0..1=LSD, 1=locked)
	wL, wR      *Wheel
	antiRollBar *AntiRollBar
}

// NewDifferential creates a per-axle differential with the given torque bias weight, lock ratio, and anti-roll bar.
func NewDifferential(bias, lock float64, antiRollBar *AntiRollBar) *Differential {
	d := &Differential{
		antiRollBar: antiRollBar,
	}
	d.SetBias(bias)
	d.SetLock(lock)
	return d
}

// Mount associates the differential and its anti-roll bar with the given context.
func (d *Differential) Mount(ctx *Context) {
	if d.antiRollBar != nil {
		d.antiRollBar.Mount(ctx)
	}
}

// AddWheel assigns a wheel to the left or right half-shaft of this differential and its anti-roll bar.
func (d *Differential) AddWheel(wheel *Wheel, left bool) {
	if left {
		d.wL = wheel
	} else {
		d.wR = wheel
	}
	if d.antiRollBar != nil {
		d.antiRollBar.AddWheel(wheel, left)
	}
}

// GetAntiRollBar returns the anti-roll bar coupled to this axle differential.
func (d *Differential) GetAntiRollBar() *AntiRollBar {
	return d.antiRollBar
}

// ComputeAntiRollBar applies the axle anti-roll bar coupling if configured.
func (d *Differential) ComputeAntiRollBar() {
	if d.antiRollBar != nil {
		d.antiRollBar.Compute()
	}
}

// SetBias sets the relative torque share weight for this axle, clamped to [0, 1].
func (d *Differential) SetBias(bias float64) {
	d.bias = clamp01(bias)
}

// GetBias returns the relative torque share weight for this axle.
func (d *Differential) GetBias() float64 {
	return d.bias
}

// SetLock sets the axle differential lock ratio, clamped to [0, 1].
func (d *Differential) SetLock(lock float64) {
	d.lock = clamp01(lock)
}

// GetLock returns the axle differential lock ratio, from 0 (open) to 1 (locked).
func (d *Differential) GetLock() float64 {
	return d.lock
}

// AxleStats returns total normal load, average signed angular velocity, and driven wheel count on this axle.
func (d *Differential) AxleStats() (float64, float64, int) {
	var totalLoad, totalSpin float64
	var count int
	if d.wL != nil && d.wL.IsDrive() {
		totalLoad += d.wL.GetNormalLoad()
		totalSpin += d.wL.angularVelocity
		count++
	}
	if d.wR != nil && d.wR.IsDrive() {
		totalLoad += d.wR.GetNormalLoad()
		totalSpin += d.wR.angularVelocity
		count++
	}
	if count == 0 {
		return 0.0, 0.0, 0
	}
	return totalLoad, totalSpin / float64(count), count
}

// Compute distributes axleTorque between the driven left and right wheels on this axle.
func (d *Differential) Compute(axleTorque float64) {
	leftDrive := d.wL != nil && d.wL.IsDrive()
	rightDrive := d.wR != nil && d.wR.IsDrive()

	if d.wL != nil && !leftDrive {
		d.wL.SetDriveTorque(0.0)
	}
	if d.wR != nil && !rightDrive {
		d.wR.SetDriveTorque(0.0)
	}

	if !leftDrive && !rightDrive {
		return
	}
	if leftDrive && !rightDrive {
		d.wL.SetDriveTorque(axleTorque)
		return
	}
	if rightDrive && !leftDrive {
		d.wR.SetDriveTorque(axleTorque)
		return
	}

	w0 := d.wL
	w1 := d.wR
	load0 := w0.GetNormalLoad()
	load1 := w1.GetNormalLoad()
	totalLoad := load0 + load1
	if totalLoad <= 1e-6 {
		half := 0.5 * axleTorque
		w0.SetDriveTorque(half)
		w1.SetDriveTorque(half)
		return
	}

	minLoad := math.Min(load0, load1)
	openEfficiency := (2.0 * minLoad) / totalLoad

	// On-ground wheels with traction receive a balanced 50/50 base split so tiny surface bumps
	// do not induce violent torque-steer; load-transfer locking engages when a wheel loses traction.
	t0 := 0.5 * axleTorque
	t1 := 0.5 * axleTorque
	if openEfficiency < 0.25 {
		openTorque := 0.5 * axleTorque * openEfficiency
		loadShare0 := load0 / totalLoad
		loadShare1 := load1 / totalLoad
		t0 = (1.0-d.lock)*openTorque + d.lock*(axleTorque*loadShare0)
		t1 = (1.0-d.lock)*openTorque + d.lock*(axleTorque*loadShare1)
	}

	// Kinematic half-shaft LSD coupling: viscous + torque-sensitive ramp locking
	// transfers torque from the faster half-shaft to the slower one while conserving axleTorque.
	if d.lock > 0.0 {
		deltaOmega := w1.angularVelocity - w0.angularVelocity
		viscousBias := d.lock * 15.0 * deltaOmega
		rampBias := d.lock * 0.35 * math.Abs(axleTorque) * math.Tanh(deltaOmega*0.5)
		lockTorque := viscousBias + rampBias
		maxLock := d.lock * 0.45 * math.Max(math.Abs(axleTorque), 100.0)
		if lockTorque > maxLock {
			lockTorque = maxLock
		} else if lockTorque < -maxLock {
			lockTorque = -maxLock
		}
		t0 += lockTorque
		t1 -= lockTorque
	}

	w0.SetDriveTorque(t0)
	w1.SetDriveTorque(t1)
}
