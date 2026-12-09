package vehicle

import "math"

// Differential distributes engine torque across driven axles (center diff / AWD bias + lock)
// and between left/right wheels on each axle (open, limited-slip, or locked).
type Differential struct {
	frontBias       float64 // [0..1] fraction of total torque sent to front axle in AWD
	centerLock      float64 // [0..1] center axle-to-axle lock ratio (0=open/fixed bias, 1=locked)
	frontLock       float64 // [0..1] front axle lock ratio (0=open, 0..1=LSD, 1=locked)
	rearLock        float64 // [0..1] rear axle lock ratio (0=open, 0..1=LSD, 1=locked)
	wheels          []*Wheel
	wheelsLen       int
	driveWheelCount int
}

// NewDifferential creates a differential with the given AWD front bias and axle lock ratios.
func NewDifferential(frontBias, frontLock, rearLock float64) *Differential {
	d := &Differential{
		wheels:          make([]*Wheel, 0, 8),
		driveWheelCount: 0,
	}
	d.SetFrontBias(frontBias)
	d.SetLock(frontLock, rearLock)
	return d
}

func (d *Differential) AddWheel(wheel *Wheel) {
	wheel.SetIndex(d.wheelsLen)
	d.wheels = append(d.wheels, wheel)
	d.wheelsLen = len(d.wheels)

	d.driveWheelCount = 0
	for i := 0; i < d.wheelsLen; i++ {
		if d.wheels[i].IsDrive() {
			d.driveWheelCount++
		}
	}
}

func (d *Differential) WheelLen() int {
	return d.wheelsLen
}

func (d *Differential) GetDriveWheelCount() int {
	return d.driveWheelCount
}

// GetWheelAt returns the wheel at index i, or nil if i is out of range.
func (d *Differential) GetWheelAt(i int) *Wheel {
	return d.wheels[i]
}

// GetWheelsLen returns the number of wheels currently attached to the vehicle.
func (d *Differential) GetWheelsLen() int {
	return d.wheelsLen
}

// SetCenterLock sets the center differential lock ratio [0..1] between front and rear axles.
func (d *Differential) SetCenterLock(lock float64) {
	d.centerLock = clamp01(lock)
}

// GetCenterLock returns the center differential lock ratio [0..1].
func (d *Differential) GetCenterLock() float64 {
	return d.centerLock
}

// SetFrontBias sets the center differential torque split [0..1] toward the front axle.
func (d *Differential) SetFrontBias(bias float64) {
	d.frontBias = clamp01(bias)
}

// SetLock sets the front and rear axle differential lock ratios [0..1].
func (d *Differential) SetLock(frontLock, rearLock float64) {
	d.frontLock = clamp01(frontLock)
	d.rearLock = clamp01(rearLock)
}

// GetFrontBias returns the center differential front torque bias [0..1].
func (d *Differential) GetFrontBias() float64 {
	return d.frontBias
}

// GetFrontLock returns the front axle lock ratio [0..1].
func (d *Differential) GetFrontLock() float64 {
	return d.frontLock
}

// GetRearLock returns the rear axle lock ratio [0..1].
func (d *Differential) GetRearLock() float64 {
	return d.rearLock
}

// Distribute splits totalTorque across driven axles and left/right wheels with zero heap allocations.
func (d *Differential) Distribute(totalTorque float64) {
	var frontCount, rearCount int
	for i := range d.wheels {
		w := d.wheels[i]
		w.SetDriveTorque(0.0)
		if !w.isDrive {
			continue
		}
		if w.isFront {
			frontCount++
		} else {
			rearCount++
		}
	}

	if frontCount == 0 && rearCount == 0 {
		return
	}

	var frontTorque, rearTorque float64
	if frontCount > 0 && rearCount > 0 {
		frontLoad, frontSpin := d.axleStats(true, frontCount)
		rearLoad, rearSpin := d.axleStats(false, rearCount)
		totalLoad := frontLoad + rearLoad
		frontShare := d.frontBias
		if d.centerLock > 0.0 && totalLoad > 1e-6 {
			loadShare := frontLoad / totalLoad
			spinBias := (frontSpin - rearSpin) * 0.04
			if spinBias > 0.4 {
				spinBias = 0.4
			} else if spinBias < -0.4 {
				spinBias = -0.4
			}
			lockedShare := clamp01(loadShare - spinBias)
			frontShare = (1.0-d.centerLock)*d.frontBias + d.centerLock*lockedShare
		}
		frontTorque = totalTorque * frontShare
		rearTorque = totalTorque * (1.0 - frontShare)
	} else if frontCount > 0 {
		frontTorque = totalTorque
	} else {
		rearTorque = totalTorque
	}

	if frontCount > 0 {
		d.distributeAxleTorque(frontTorque, d.frontLock, true, frontCount)
	}
	if rearCount > 0 {
		d.distributeAxleTorque(rearTorque, d.rearLock, false, rearCount)
	}
}

func (d *Differential) distributeAxleTorque(axleTorque, lock float64, isFront bool, count int) {
	if count == 1 {
		for i := range d.wheels {
			w := d.wheels[i]
			if w.isDrive && w.isFront == isFront {
				w.SetDriveTorque(axleTorque)
				return
			}
		}
		return
	}

	if count > 2 {
		perWheel := axleTorque / float64(count)
		for i := range d.wheels {
			w := d.wheels[i]
			if w.isDrive && w.isFront == isFront {
				w.SetDriveTorque(perWheel)
			}
		}
		return
	}

	var w0, w1 *Wheel
	for i := range d.wheels {
		w := d.wheels[i]
		if !w.isDrive || w.isFront != isFront {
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

	// Mechanical viscous LSD reaction torque proportional to axle half-shaft speed difference (delta omega)
	if lock > 0.0 {
		deltaOmega := w1.angularVelocity - w0.angularVelocity
		viscousBias := lock * 15.0 * deltaOmega
		maxBias := 0.35 * math.Abs(axleTorque)
		if viscousBias > maxBias {
			viscousBias = maxBias
		} else if viscousBias < -maxBias {
			viscousBias = -maxBias
		}
		t0 += viscousBias
		t1 -= viscousBias
	}

	w0.SetDriveTorque(t0)
	w1.SetDriveTorque(t1)
}

func (d *Differential) axleStats(isFront bool, count int) (float64, float64) {
	var totalLoad, totalSpin float64
	for i := range d.wheels {
		w := d.wheels[i]
		if w.isDrive && w.isFront == isFront {
			totalLoad += w.NormalLoad()
			totalSpin += math.Abs(w.angularVelocity)
		}
	}
	return totalLoad, totalSpin / float64(count)
}

func clamp01(v float64) float64 {
	if v < 0.0 {
		return 0.0
	}
	if v > 1.0 {
		return 1.0
	}
	return v
}
