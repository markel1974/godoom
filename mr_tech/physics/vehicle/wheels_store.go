package vehicle

// WheelsStore stores and categorizes wheels by position and drive role for a vehicle.
type WheelsStore struct {
	ctx             *Context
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

// Mount associates the wheel store with the given context.
func (v *WheelsStore) Mount(ctx *Context) {
	v.ctx = ctx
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

// SetSuspensionGeometry configures motion ratio, progressive spring rate, and bump stop per axle.
func (v *WheelsStore) SetSuspensionGeometry(isFront bool, motionRatio, progressiveCoeff, bumpStopStart, bumpStopStiffness float64) {
	for _, wheel := range v.wheels {
		if wheel.isFront == isFront {
			wheel.suspension.SetGeometry(motionRatio, progressiveCoeff, bumpStopStart, bumpStopStiffness)
		}
	}
}

// SetSuspensionKinematics configures travel-dependent camber, motion ratio, and instant-center curves per axle.
func (v *WheelsStore) SetSuspensionKinematics(isFront bool, staticCamber, camberGain, motionRatioSlope, antiSquatSlope, rollCenterSlope float64) {
	for _, wheel := range v.wheels {
		if wheel.isFront == isFront {
			wheel.suspension.SetKinematics(staticCamber, camberGain, motionRatioSlope, antiSquatSlope, rollCenterSlope)
		}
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

// Prepare applies steering and braking inputs to all wheels, then computes their spring compression.
func (v *WheelsStore) Prepare(steeringAngle, wheelbase, halfWidth, brakeInput float64, handbrakeInput bool) {
	for _, wheel := range v.wheels {
		wheel.SetSteeringAngle(steeringAngle, wheelbase, halfWidth)
		wheel.SetBrake(brakeInput, handbrakeInput)
		wheel.ComputeSpringCompression()
	}
}

// Compute applies suspension, tire, anti-pitch, and roll-center forces for all wheels to the chassis.
func (v *WheelsStore) Compute() {
	ent := v.ctx.GetEntity()
	// Apply suspension normal forces to chassis
	for _, wheel := range v.wheels {
		fx, fy, fz, mx, my, mz, ok := wheel.ComputeSuspensionForce()
		if !ok {
			continue
		}
		ent.AddForceAtPoint(fx, fy, fz, mx, my, mz)
	}
	dt := v.ctx.GetDt()
	a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z := v.ctx.GetAxes()
	cx, cy, cz := v.ctx.GetCenter()

	// Compute Tire Friction (Traction, Braking, Cornering Lateral Grip)
	for _, wheel := range v.wheels {
		totalFx, totalFy, totalFz, hitPoint0, hitPoint1, ok := wheel.ComputeTireFriction()
		if !ok {
			continue
		}
		// Apply tire forces at the physical ground contact point
		ent.AddForceAtPoint(totalFx, totalFy, totalFz, hitPoint0, hitPoint1, wheel.GetHitPoint2())
		// Apply geometric suspension-link anti-squat / anti-dive & roll-center reaction couples along +a2
		hpX, hpY, _ := wheel.GetHardpoint()
		if antiF := wheel.GetAntiPitchForce(cz); antiF != 0.0 {
			ent.AddForceAtPoint(a2x*antiF, a2y*antiF, a2z*antiF, cx+hpX*a0x, cy+hpX*a0y, cz+hpX*a0z)
			ent.AddForce(-a2x*antiF, -a2y*antiF, -a2z*antiF)
		}
		if rcF := wheel.GetRollCenterForce(cz); rcF != 0.0 {
			ent.AddForceAtPoint(a2x*rcF, a2y*rcF, a2z*rcF, cx+hpY*a1x, cy+hpY*a1y, cz+hpY*a1z)
			ent.AddForce(-a2x*rcF, -a2y*rcF, -a2z*rcF)
		}
		wheel.ComputeRollingVisualRotationAngle(dt)
	}
}
