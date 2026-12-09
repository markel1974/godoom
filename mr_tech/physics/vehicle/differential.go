package vehicle

import "math"

// Differential models drivetrain torque distribution across driven wheels with configurable axle bias and lock ratios.
type Differential struct {
	frontBias       float64 // [0..1] fraction of total torque sent to front axle in AWD
	centerLock      float64 // [0..1] center axle-to-axle lock ratio (0=open/fixed bias, 1=locked)
	frontLock       float64 // [0..1] front axle lock ratio (0=open, 0..1=LSD, 1=locked)
	rearLock        float64 // [0..1] rear axle lock ratio (0=open, 0..1=LSD, 1=locked)
	wheels          []*Wheel
	wheelsDrive     []*Wheel
	frontWheelCount int
	rearWheelCount  int
	frontDriveCount int
	rearDriveCount  int
}

// NewDifferential creates a differential with the given front torque bias and front/rear lock ratios.
func NewDifferential(frontBias, frontLock, rearLock float64) *Differential {
	d := &Differential{
		wheels:      make([]*Wheel, 0, 8),
		wheelsDrive: make([]*Wheel, 0, 8),
	}
	d.SetFrontBias(frontBias)
	d.SetLock(frontLock, rearLock)
	return d
}

// AddWheel adds a wheel, assigns its index, updates the wheel count, and recalculates drive wheel count.
func (d *Differential) AddWheel(wheel *Wheel) {
	wheel.SetIndex(len(d.wheels))
	d.wheels = append(d.wheels, wheel)
}

// Finalize refreshes the cached list of driven wheels and per-axle wheel/drive counters.
func (d *Differential) Finalize() {
	d.wheelsDrive = d.wheelsDrive[:0]
	d.frontWheelCount = 0
	d.rearWheelCount = 0
	d.frontDriveCount = 0
	d.rearDriveCount = 0
	for _, wheel := range d.wheels {
		if wheel.IsFront() {
			d.frontWheelCount++
		} else {
			d.rearWheelCount++
		}
		if wheel.IsDrive() {
			d.wheelsDrive = append(d.wheelsDrive, wheel)
			if wheel.IsFront() {
				d.frontDriveCount++
			} else {
				d.rearDriveCount++
			}
		} else {
			wheel.SetDriveTorque(0.0)
		}
	}
}

// GetWheelsLen returns the number of wheels attached to the differential.
func (d *Differential) GetWheelsLen() int {
	return len(d.wheels)
}

// GetWheelAt returns the wheel at index i.
func (d *Differential) GetWheelAt(i int) *Wheel {
	return d.wheels[i]
}

// GetWheelDriveLen returns the number of wheels currently configured as driven.
func (d *Differential) GetWheelDriveLen() int {
	return len(d.wheelsDrive)
}

// GetWheelDriveAt returns the driven wheel at idx.
func (d *Differential) GetWheelDriveAt(idx int) *Wheel {
	return d.wheelsDrive[idx]
}

// SetCenterLock sets the center axle-to-axle lock ratio, clamped to the range [0, 1].
func (d *Differential) SetCenterLock(lock float64) {
	d.centerLock = clamp01(lock)
}

// GetCenterLock returns the center axle-to-axle lock ratio, from 0 open/fixed bias to 1 locked.
func (d *Differential) GetCenterLock() float64 {
	return d.centerLock
}

// SetFrontBias sets the AWD front axle torque bias, clamped to the range [0..1].
func (d *Differential) SetFrontBias(bias float64) {
	d.frontBias = clamp01(bias)
}

// SetLock sets the front and rear axle differential lock ratios, clamping each value to [0, 1].
func (d *Differential) SetLock(frontLock, rearLock float64) {
	d.frontLock = clamp01(frontLock)
	d.rearLock = clamp01(rearLock)
}

// GetFrontBias returns the fraction of total torque biased to the front axle.
func (d *Differential) GetFrontBias() float64 {
	return d.frontBias
}

// GetFrontLock returns the front axle lock ratio, where 0 is open and 1 is locked.
func (d *Differential) GetFrontLock() float64 {
	return d.frontLock
}

// GetRearLock returns the rear axle lock ratio, from 0 for open to 1 for locked.
func (d *Differential) GetRearLock() float64 {
	return d.rearLock
}

// Distribute applies totalTorque across drive wheels using axle bias, lock settings, load, and wheel spin.
func (d *Differential) Distribute(totalTorque float64) {
	for _, wheel := range d.wheelsDrive {
		wheel.SetDriveTorque(0.0)
	}

	if d.frontDriveCount == 0 && d.rearDriveCount == 0 {
		return
	}

	var frontTorque, rearTorque float64
	if d.frontDriveCount > 0 && d.rearDriveCount > 0 {
		frontLoad, frontSpin := d.AxleStats(true, d.frontDriveCount)
		rearLoad, rearSpin := d.AxleStats(false, d.rearDriveCount)
		totalLoad := frontLoad + rearLoad
		frontShare := d.frontBias
		if d.centerLock > 0.0 && totalLoad > 1e-6 {
			// Kinematic center differential coupling: transfer torque from faster-spinning axle
			// to slower-spinning axle via viscous + torque-sensitive ramp locking, preserving totalTorque.
			deltaAxleOmega := rearSpin - frontSpin
			viscousTransfer := d.centerLock * 18.0 * deltaAxleOmega
			rampTransfer := d.centerLock * 0.35 * math.Abs(totalTorque) * math.Tanh(deltaAxleOmega*0.5)
			loadBias := (frontLoad/totalLoad - d.frontBias) * d.centerLock * totalTorque
			frontTorque = totalTorque*frontShare + viscousTransfer + rampTransfer + loadBias
			// Clamp so neither axle exceeds [0, totalTorque] in drive direction
			if totalTorque >= 0.0 {
				if frontTorque < 0.0 {
					frontTorque = 0.0
				} else if frontTorque > totalTorque {
					frontTorque = totalTorque
				}
			} else {
				if frontTorque > 0.0 {
					frontTorque = 0.0
				} else if frontTorque < totalTorque {
					frontTorque = totalTorque
				}
			}
			rearTorque = totalTorque - frontTorque
		} else {
			frontTorque = totalTorque * frontShare
			rearTorque = totalTorque * (1.0 - frontShare)
		}
	} else if d.frontDriveCount > 0 {
		frontTorque = totalTorque
	} else {
		rearTorque = totalTorque
	}

	if d.frontDriveCount > 0 {
		d.distributeAxleTorque(frontTorque, d.frontLock, true, d.frontDriveCount)
	}
	if d.rearDriveCount > 0 {
		d.distributeAxleTorque(rearTorque, d.rearLock, false, d.rearDriveCount)
	}
}

// distributeAxleTorque assigns axle torque to driven wheels on the selected axle, applying load and lock bias.
func (d *Differential) distributeAxleTorque(axleTorque, lock float64, isFront bool, count int) {
	if count == 1 {
		for _, w := range d.wheelsDrive {
			if w.isFront == isFront {
				w.SetDriveTorque(axleTorque)
				return
			}
		}
		return
	}

	if count > 2 {
		perWheel := axleTorque / float64(count)
		for _, w := range d.wheelsDrive {
			if w.isFront == isFront {
				w.SetDriveTorque(perWheel)
			}
		}
		return
	}

	var w0, w1 *Wheel
	for _, w := range d.wheelsDrive {
		if w.isFront != isFront {
			continue
		}
		if w0 == nil {
			w0 = w
		} else {
			w1 = w
			break
		}
	}

	if w0 == nil || w1 == nil {
		return
	}

	load0 := w0.NormalLoad()
	load1 := w1.NormalLoad()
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
		t0 = (1.0-lock)*openTorque + lock*(axleTorque*loadShare0)
		t1 = (1.0-lock)*openTorque + lock*(axleTorque*loadShare1)
	}

	// Kinematic half-shaft LSD coupling: viscous + torque-sensitive ramp locking
	// transfers torque from the faster half-shaft to the slower one while conserving axleTorque.
	if lock > 0.0 {
		deltaOmega := w1.angularVelocity - w0.angularVelocity
		viscousBias := lock * 15.0 * deltaOmega
		rampBias := lock * 0.35 * math.Abs(axleTorque) * math.Tanh(deltaOmega*0.5)
		lockTorque := viscousBias + rampBias
		maxLock := lock * 0.45 * math.Max(math.Abs(axleTorque), 100.0)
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

// AxleStats returns total normal load and average signed angular velocity for driven wheels on the selected axle.
func (d *Differential) AxleStats(isFront bool, count int) (float64, float64) {
	var totalLoad, totalSpin float64
	for _, w := range d.wheelsDrive {
		if w.isFront == isFront {
			totalLoad += w.NormalLoad()
			totalSpin += w.angularVelocity
		}
	}
	return totalLoad, totalSpin / float64(count)
}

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
