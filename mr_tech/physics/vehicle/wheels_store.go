package vehicle

import "github.com/markel1974/godoom/mr_tech/physics/rigid_body"

// WheelsStore stores and categorizes wheels by position and drive role for a vehicle.
type WheelsStore struct {
	wheels          []*Wheel
	wheelsDrive     []*Wheel
	frontWheelCount int
	rearWheelCount  int
	frontDriveCount int
	rearDriveCount  int
}

// NewWheelsStore creates an empty wheels store with initialized wheel and driven-wheel collections.
func NewWheelsStore() *WheelsStore {
	return &WheelsStore{
		wheels:      make([]*Wheel, 0, 8),
		wheelsDrive: make([]*Wheel, 0, 8),
	}
}

// Mount associates the wheel store with the given rigid body entity.
func (v *WheelsStore) Mount(_ *rigid_body.Entity) {
}

// AddWheel adds a wheel, assigns its index, updates the wheel count, and recalculates drive wheel count.
func (v *WheelsStore) AddWheel(wheel *Wheel) {
	wheel.SetIndex(len(v.wheels))
	v.wheels = append(v.wheels, wheel)
}

// Finalize refreshes the cached list of driven wheels and per-axle wheel/drive counters.
func (v *WheelsStore) Finalize() {
	v.wheelsDrive = v.wheelsDrive[:0]
	v.frontWheelCount = 0
	v.rearWheelCount = 0
	v.frontDriveCount = 0
	v.rearDriveCount = 0
	for _, wheel := range v.wheels {
		if wheel.IsFront() {
			v.frontWheelCount++
		} else {
			v.rearWheelCount++
		}
		if wheel.IsDrive() {
			v.wheelsDrive = append(v.wheelsDrive, wheel)
			if wheel.IsFront() {
				v.frontDriveCount++
			} else {
				v.rearDriveCount++
			}
		} else {
			wheel.SetDriveTorque(0.0)
		}
	}
}

// GetWheelsLen returns the number of wheels attached to the differential.
func (v *WheelsStore) GetWheelsLen() int {
	return len(v.wheels)
}

// GetWheelAt returns the wheel at index i.
func (v *WheelsStore) GetWheelAt(i int) *Wheel {
	return v.wheels[i]
}

// GetWheelsDriveLen returns the number of wheels currently configured as driven.
func (v *WheelsStore) GetWheelsDriveLen() int {
	return len(v.wheelsDrive)
}

// GetWheelDriveAt returns the driven wheel at idx.
func (v *WheelsStore) GetWheelDriveAt(idx int) *Wheel {
	return v.wheelsDrive[idx]
}

// GetFrontDriveCount returns the cached number of driven front wheels.
func (v *WheelsStore) GetFrontDriveCount() int {
	return v.frontDriveCount
}

// GetRearDriveCount returns the number of rear wheels configured as driven.
func (v *WheelsStore) GetRearDriveCount() int {
	return v.rearDriveCount
}

// SetABSEnabled enables or disables ABS slip modulation across all wheels.
func (v *WheelsStore) SetABSEnabled(enabled bool) {
	for _, wheel := range v.wheels {
		wheel.brake.SetABSEnabled(enabled)
	}
}

// SetEBDEnabled enables or disables EBD load-proportional brake distribution across all wheels.
func (v *WheelsStore) SetEBDEnabled(enabled bool) {
	for _, wheel := range v.wheels {
		wheel.brake.SetEBDEnabled(enabled)
	}
}

// GetAverages returns the average driven-wheel angular velocity and wheel speed.
// It returns zero values when no driven wheels are configured.
func (v *WheelsStore) GetAverages() (float64, float64) {
	avgDriveOmega := float64(0)
	avgWheelSpeed := float64(0)
	if driveWheelCount := len(v.wheelsDrive); driveWheelCount > 0 {
		for _, wheel := range v.wheelsDrive {
			angularVelocity := wheel.GetAngularVelocity()
			avgDriveOmega += angularVelocity
			avgWheelSpeed += angularVelocity * wheel.GetRadius()
		}
		avgDriveOmega /= float64(driveWheelCount)
		avgWheelSpeed /= float64(driveWheelCount)
	}
	return avgDriveOmega, avgWheelSpeed
}
