package vehicle

import (
	"fmt"
	"math"
)

// Differentials manages a collection of axle differentials for mounting, wheel assignment, and torque distribution.
type Differentials struct {
	container       []*Differential
	centerLock      float64
	axleLongOffsets []float64 // Longitudinal X offset per axle index [0..N-1]
	wheelbase       float64
}

// NewDifferentials creates and returns an empty Differentials collection.
func NewDifferentials(axleCount int, frontBias, frontLock, rearLock, antiRollBarStiffness float64) *Differentials {
	ds := &Differentials{
		centerLock: 0,
		container:  make([]*Differential, axleCount),
	}
	for idx := range ds.container {
		antiRollBar := NewAntiRollBar(antiRollBarStiffness)
		ds.container[idx] = NewDifferential(0.0, 0.0, antiRollBar)
	}
	ds.SetDifferential(frontBias, frontLock, rearLock)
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
		differential := ds.container[axleIdx]
		differential.AddWheel(wheel, isLeft)
	} else {
		fmt.Println("Invalid differential axle index:", axleIdx)
	}
}

// UpdateAxleOffset sets the wheelbase and initializes axle longitudinal offsets from front to rear distances.
func (ds *Differentials) UpdateAxleOffset(frontDist, rearDist float64) {
	ds.wheelbase = frontDist + rearDist
	axleCount := len(ds.container)
	if axleCount > 0 {
		ds.axleLongOffsets = make([]float64, axleCount)
		if axleCount == 1 {
			ds.axleLongOffsets[0] = frontDist
		} else {
			span := frontDist + rearDist
			denom := float64(axleCount - 1)
			for i := range axleCount {
				t := float64(i) / denom
				ds.axleLongOffsets[i] = frontDist - t*span
			}
		}
	}
}

// SetAxleOffset sets the longitudinal X offset for an axle index and recomputes the wheelbase.
func (ds *Differentials) SetAxleOffset(axle int, longOffset float64) {
	if axle < 0 {
		return
	}
	if axle >= len(ds.axleLongOffsets) {
		grown := make([]float64, axle+1)
		copy(grown, ds.axleLongOffsets)
		ds.axleLongOffsets = grown
	}
	ds.axleLongOffsets[axle] = longOffset
	ds.recomputeWheelbase()
}

// SetAxleOffsets replaces all axle longitudinal offsets and recomputes the wheelbase.
func (ds *Differentials) SetAxleOffsets(offsets []float64) {
	if len(offsets) == 0 {
		return
	}
	ds.axleLongOffsets = make([]float64, len(offsets))
	copy(ds.axleLongOffsets, offsets)
	ds.recomputeWheelbase()
}

// GetAxleOffset returns the longitudinal X offset for axleIdx and whether the axle index is configured.
func (ds *Differentials) GetAxleOffset(axleIdx int, isLeft bool, halfWidth, downDist float64) (float64, float64, float64, bool) {
	if axleIdx >= 0 && axleIdx < len(ds.axleLongOffsets) {
		if !isLeft {
			return ds.axleLongOffsets[axleIdx], -halfWidth, downDist, true
		}
		return ds.axleLongOffsets[axleIdx], halfWidth, downDist, true
	}
	return 0, 0, 0, false
}

// GetWheelbase returns the current wheelbase distance between the frontmost and rearmost configured axles.
func (ds *Differentials) GetWheelbase() float64 {
	return ds.wheelbase
}

// GetDifferential returns the differential for the given axle index, or nil if the index is out of range.
func (ds *Differentials) GetDifferential(axle int) *Differential {
	if axle < 0 || axle >= len(ds.container) {
		return nil
	}
	return ds.container[axle]
}

// SetAxle configures the torque bias weight and lock ratio for a specific axle index.
func (ds *Differentials) SetAxle(axleIdx int, bias, lock float64) {
	if axleIdx < 0 || axleIdx >= len(ds.container) || ds.container[axleIdx] == nil {
		return
	}
	differential := ds.container[axleIdx]
	differential.SetBias(bias)
	differential.SetLock(lock)
}

// SetDifferential configures front/rear torque bias and lock ratios across all axles:
// axle 0 receives frontBias/frontLock, while axles 1..N-1 share (1-frontBias) equally with rearLock.
func (ds *Differentials) SetDifferential(frontBias, frontLock, rearLock float64) {
	n := len(ds.container)
	if n == 0 {
		return
	}
	if n == 1 {
		ds.SetAxle(0, 1.0, frontLock)
		return
	}
	fb := clamp01(frontBias)
	rearBiasEach := (1.0 - fb) / float64(n-1)
	ds.SetAxle(0, fb, frontLock)
	for idx := 1; idx < n; idx++ {
		ds.SetAxle(idx, rearBiasEach, rearLock)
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
// Uses unified kinematic center-differential coupling (bias, load, viscous, and ramp transfer) for any N >= 2 driven axles.
func (ds *Differentials) Compute(totalTorque float64) {
	centerLock := ds.centerLock
	var firstDriven *Differential
	var drivenCount int
	var totalBias, totalLoad, sumSpin float64

	for _, d := range ds.container {
		d.ComputeAntiRollBar()
		load, spin, count := d.AxleStats()
		if count == 0 {
			d.Compute(0.0)
			continue
		}
		drivenCount++
		if firstDriven == nil {
			firstDriven = d
		}
		totalBias += d.bias
		totalLoad += load
		sumSpin += spin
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

	invCount := 1.0 / float64(drivenCount)
	avgSpin := sumSpin * invCount

	if centerLock <= 0.0 || totalLoad <= 1e-6 {
		for _, d := range ds.container {
			_, _, count := d.AxleStats()
			if count == 0 {
				continue
			}
			share := invCount
			if totalBias > 1e-6 {
				share = d.bias / totalBias
			}
			d.Compute(totalTorque * share)
		}
		return
	}

	// compute clamped raw torques with kinematic spin transfer + load bias across all driven axles
	var sumRaw float64
	for _, d := range ds.container {
		load, spin, count := d.AxleStats()
		if count == 0 {
			continue
		}
		raw := ds.axleCenterCoupledTorque(d.GetBias(), load, spin, count, totalBias, totalLoad, avgSpin, invCount, centerLock, totalTorque)
		sumRaw += raw
	}

	// normalize so totalTorque is conserved exactly across all driven axles
	scale := 1.0
	hasSum := math.Abs(sumRaw) > 1e-6 && math.Abs(totalTorque) > 1e-6
	if hasSum {
		scale = totalTorque / sumRaw
	}
	for _, d := range ds.container {
		load, spin, count := d.AxleStats()
		if count == 0 {
			continue
		}
		bias := d.GetBias()
		if hasSum {
			raw := ds.axleCenterCoupledTorque(bias, load, spin, count, totalBias, totalLoad, avgSpin, invCount, centerLock, totalTorque)
			d.Compute(raw * scale)
		} else {
			share := invCount
			if totalBias > 1e-6 {
				share = bias / totalBias
			}
			d.Compute(totalTorque * share)
		}
	}
}

// axleCenterCoupledTorque computes an axle torque share using bias, load, spin delta, and center lock coupling.
// It clamps the result to the signed total torque range.
func (ds *Differentials) axleCenterCoupledTorque(bias, load, spin float64, _ int, totalBias, totalLoad, avgSpin, invCount, centerLock, totalTorque float64) float64 {
	baseShare := invCount
	if totalBias > 1e-6 {
		baseShare = bias / totalBias
	}
	loadShare := load / totalLoad
	deltaSpin := avgSpin - spin
	viscousTransfer := centerLock * 36.0 * deltaSpin
	rampTransfer := centerLock * 0.35 * math.Abs(totalTorque) * math.Tanh(deltaSpin)
	raw := totalTorque*((1.0-centerLock)*baseShare+centerLock*loadShare) + viscousTransfer + rampTransfer
	if totalTorque >= 0.0 {
		if raw < 0.0 {
			raw = 0.0
		} else if raw > totalTorque {
			raw = totalTorque
		}
	} else {
		if raw > 0.0 {
			raw = 0.0
		} else if raw < totalTorque {
			raw = totalTorque
		}
	}
	return raw
}

// recomputeWheelbase updates the wheelbase from the span between configured axle longitudinal offsets.
func (ds *Differentials) recomputeWheelbase() {
	if len(ds.axleLongOffsets) < 2 {
		return
	}
	minX, maxX := ds.axleLongOffsets[0], ds.axleLongOffsets[0]
	for _, x := range ds.axleLongOffsets[1:] {
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
	}
	ds.wheelbase = maxX - minX
}
