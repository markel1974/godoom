package vehicle

// Steer smooths normalized steering input and converts it to a steering angle.
type Steer struct {
	ctx           *Context
	maxSteerAngle float64 // Maximum steering lock (radians)
	steerSlewRate float64
	currentSteer  float64 // [-1..+1] smoothed steer state
}

// NewSteer creates a steering controller with the given maximum steering angle in radians.
func NewSteer(maxSteerAngle, steerSlewRate float64) *Steer {
	return &Steer{
		maxSteerAngle: maxSteerAngle,
		steerSlewRate: steerSlewRate,
	}
}

// Mount associates the steer with the given context.
func (v *Steer) Mount(ctx *Context) {
	v.ctx = ctx
}

// SetMaxSteerAngle sets the maximum steering lock angle in radians.
func (v *Steer) SetMaxSteerAngle(rad float64) {
	v.maxSteerAngle = rad
}

// Compute smooths the steering input over dt and returns the resulting steering angle in radians.
func (v *Steer) Compute(steerInput float64) float64 {
	// Smooth steering slew toward target steerInput to avoid abrupt 1-frame snap oscillations
	//const steerSlewRate = 10.0
	dt := v.ctx.GetDt()
	maxSteerStep := v.steerSlewRate * dt
	steerDelta := steerInput - v.currentSteer
	if steerDelta > maxSteerStep {
		steerDelta = maxSteerStep
	} else if steerDelta < -maxSteerStep {
		steerDelta = -maxSteerStep
	}
	v.currentSteer += steerDelta

	steeringAngle := v.currentSteer * v.maxSteerAngle
	return steeringAngle
}
