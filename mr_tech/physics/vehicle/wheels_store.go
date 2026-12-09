package vehicle

type WheelsStore struct {
	wheels          []*Wheel
	wheelsDrive     []*Wheel
	frontWheelCount int
	rearWheelCount  int
	frontDriveCount int
	rearDriveCount  int
}

func NewWheelsStore() *WheelsStore {
	return &WheelsStore{
		wheels:      make([]*Wheel, 0, 8),
		wheelsDrive: make([]*Wheel, 0, 8),
	}
}

// AddWheel adds a wheel, assigns its index, updates the wheel count, and recalculates drive wheel count.
func (d *WheelsStore) AddWheel(wheel *Wheel) {
	wheel.SetIndex(len(d.wheels))
	d.wheels = append(d.wheels, wheel)
}

// Finalize refreshes the cached list of driven wheels and per-axle wheel/drive counters.
func (d *WheelsStore) Finalize() {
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
func (d *WheelsStore) GetWheelsLen() int {
	return len(d.wheels)
}

// GetWheelAt returns the wheel at index i.
func (d *WheelsStore) GetWheelAt(i int) *Wheel {
	return d.wheels[i]
}

// GetWheelsDriveLen returns the number of wheels currently configured as driven.
func (d *WheelsStore) GetWheelsDriveLen() int {
	return len(d.wheelsDrive)
}

// GetWheelDriveAt returns the driven wheel at idx.
func (d *WheelsStore) GetWheelDriveAt(idx int) *Wheel {
	return d.wheelsDrive[idx]
}

// GetFrontDriveCount returns the cached number of driven front wheels.
func (d *WheelsStore) GetFrontDriveCount() int {
	return d.frontDriveCount
}

// GetRearDriveCount returns the number of rear wheels configured as driven.
func (d *WheelsStore) GetRearDriveCount() int {
	return d.rearDriveCount
}
