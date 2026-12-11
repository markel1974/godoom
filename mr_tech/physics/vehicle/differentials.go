package vehicle

import (
	"fmt"
	"math"
)

// Differentials manages a collection of axle differentials for mounting, wheel assignment, and torque distribution.
type Differentials struct {
	container  []*Differential
	centerLock float64
}

// NewDifferentials creates and returns an empty Differentials collection.
func NewDifferentials(axleCount int, frontBias, frontLock, rearLock, antiRollBarStiffness float64) *Differentials {
	ds := &Differentials{
		centerLock: 0,
		container:  make([]*Differential, axleCount),
	}
	for idx := range ds.container {
		bias := 1.0 - frontBias
		lock := rearLock
		if idx == 0 {
			bias = frontBias
			lock = frontLock
		}
		antiRollBar := NewAntiRollBar(antiRollBarStiffness)
		ds.container[idx] = NewDifferential(bias, lock, antiRollBar)
	}
	return ds
}

// Mount associates all differentials in the collection with the given context.
func (ds *Differentials) Mount(ctx *Context) {
	for _, d := range ds.container {
		d.Mount(ctx)
	}
}

// AddWheel adds wheel to the differential for its axle, assigning it to the left or right side.
func (ds *Differentials) AddWheel(wheel *Wheel, isLeft bool) {
	axleIdx := wheel.GetAxle()
	if axleIdx >= 0 && axleIdx < len(ds.container) {
		ds.container[axleIdx].AddWheel(wheel, isLeft)
	} else {
		fmt.Println("Invalid differential axle index:", axleIdx)
	}
}

// GetDifferential returns the differential for the given axle index, or nil if the index is out of range.
func (ds *Differentials) GetDifferential(axle int) *Differential {
	if axle < 0 || axle >= len(ds.container) {
		return nil
	}
	return ds.container[axle]
}

// SetDifferential configures axle torque bias and front/rear differential lock ratios.
func (ds *Differentials) SetDifferential(frontBias, frontLock, rearLock float64) {
	if len(ds.container) >= 2 {
		ds.container[0].SetBias(frontBias)
		ds.container[0].SetLock(frontLock)
		ds.container[1].SetBias(1.0 - clamp01(frontBias))
		ds.container[1].SetLock(rearLock)
	} else if len(ds.container) == 1 {
		ds.container[0].SetBias(1.0)
		ds.container[0].SetLock(frontLock)
	}
}

// SetAntiRollBarStiffness sets the stiffness in newtons per meter for all configured anti-roll bars.
func (ds *Differentials) SetAntiRollBarStiffness(stiffness float64) {
	for _, d := range ds.container {
		if arb := d.GetAntiRollBar(); arb != nil {
			arb.SetStiffness(stiffness)
		}
	}
}

// SetCenterLock sets the center axle-to-axle lock ratio, clamped to [0, 1].
func (ds *Differentials) SetCenterLock(lock float64) {
	ds.centerLock = clamp01(lock)
}

// GetCenterLock returns the center axle-to-axle lock ratio.
func (ds *Differentials) GetCenterLock() float64 {
	return ds.centerLock
}

// GetContainer returns the configured axle differentials.
func (ds *Differentials) GetContainer() []*Differential {
	return ds.container
}

// Compute applies anti-roll bars and distributes total torque across driven axle differentials.
func (ds *Differentials) Compute(totalTorque float64) {
	centerLock := ds.centerLock
	var firstDriven, secondDriven *Differential
	var drivenCount int
	var totalBias, totalLoad float64

	for _, d := range ds.container {
		d.ComputeAntiRollBar()
		load, _, count := d.AxleStats()
		if count == 0 {
			d.Compute(0.0)
			continue
		}
		drivenCount++
		if firstDriven == nil {
			firstDriven = d
		} else if secondDriven == nil {
			secondDriven = d
		}
		totalBias += d.bias
		totalLoad += load
	}

	if drivenCount == 0 {
		return
	}
	if drivenCount == 1 {
		if firstDriven != nil {
			firstDriven.Compute(totalTorque)
		}
		return
	}

	if drivenCount == 2 {
		if firstDriven == nil || secondDriven == nil {
			return
		}
		load0, spin0, _ := firstDriven.AxleStats()
		load1, spin1, _ := secondDriven.AxleStats()
		sumLoad := load0 + load1
		share0 := 0.5
		if totalBias > 1e-6 {
			share0 = firstDriven.bias / totalBias
		}
		var torque0, torque1 float64
		if centerLock > 0.0 && sumLoad > 1e-6 {
			// Kinematic center differential coupling: transfer torque from faster-spinning axle
			// to slower-spinning axle via viscous + torque-sensitive ramp locking, preserving totalTorque.
			deltaAxleOmega := spin1 - spin0
			viscousTransfer := centerLock * 18.0 * deltaAxleOmega
			rampTransfer := centerLock * 0.35 * math.Abs(totalTorque) * math.Tanh(deltaAxleOmega*0.5)
			loadBias := (load0/sumLoad - share0) * centerLock * totalTorque
			torque0 = totalTorque*share0 + viscousTransfer + rampTransfer + loadBias
			if totalTorque >= 0.0 {
				if torque0 < 0.0 {
					torque0 = 0.0
				} else if torque0 > totalTorque {
					torque0 = totalTorque
				}
			} else {
				if torque0 > 0.0 {
					torque0 = 0.0
				} else if torque0 < totalTorque {
					torque0 = totalTorque
				}
			}
			torque1 = totalTorque - torque0
		} else {
			torque0 = totalTorque * share0
			torque1 = totalTorque - torque0
		}
		firstDriven.Compute(torque0)
		secondDriven.Compute(torque1)
		return
	}

	// Multi-axle (3+ driven axles): distribute proportionally to normalized bias and load under centerLock
	invCount := 1.0 / float64(drivenCount)
	for _, d := range ds.container {
		if d == nil {
			continue
		}
		load, _, count := d.AxleStats()
		if count == 0 {
			continue
		}
		share := invCount
		if totalBias > 1e-6 {
			share = d.bias / totalBias
		}
		if centerLock > 0.0 && totalLoad > 1e-6 {
			loadShare := load / totalLoad
			share = (1.0-centerLock)*share + centerLock*loadShare
		}
		d.Compute(totalTorque * share)
	}
}
