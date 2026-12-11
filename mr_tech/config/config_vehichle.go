package config

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/geometry"
)

// EngineSpec defines engine crankshaft performance parameters for vehicle drivetrain simulation.
type EngineSpec struct {
	// Engine crankshaft parameters.
	MaxTorque   float64 `json:"maxTorque"`
	IdleRPM     float64 `json:"engineIdleRPM"`
	Inertia     float64 `json:"engineInertia"`
	RedlineRPM  float64 `json:"engineRedlineRPM"`
	RevLimitRPM float64 `json:"engineRevLimitRPM"`
	BrakeCoeff  float64 `json:"engineBrakeCoeff"`
}

// NewEngineSpec returns an EngineSpec initialized with default crankshaft and rev limit settings.
func NewEngineSpec() *EngineSpec {
	return &EngineSpec{
		MaxTorque:   120000.0,
		IdleRPM:     800.0,
		Inertia:     0.08,
		RedlineRPM:  7000.0,
		RevLimitRPM: 6850.0,
		BrakeCoeff:  0.12,
	}
}

// TransmissionSpec describes drivetrain gearing ratios and per-gear speed and torque scaling.
type TransmissionSpec struct {
	GearTopFractions []float64 `json:"gearTopFractions"`
	GearTorqueMults  []float64 `json:"gearTorqueMults"`
	GearRatios       []float64 `json:"gearRatios"`
	ReverseRatio     float64   `json:"reverseRatio"`
	FinalDrive       float64   `json:"finalDrive"`
}

// NewTransmissionSpec returns a TransmissionSpec initialized with default forward, reverse, and final drive ratios.
func NewTransmissionSpec() *TransmissionSpec {
	return &TransmissionSpec{
		GearTopFractions: []float64{0.22, 0.44, 0.68, 0.86, 1.00},
		GearTorqueMults:  []float64{1.00, 0.95, 0.90, 0.85, 0.80},
		GearRatios:       []float64{3.40, 2.15, 1.50, 1.12, 0.88},
		ReverseRatio:     3.45,
		FinalDrive:       3.55,
	}
}

// Differential describes drivetrain torque bias and axle lock ratios for vehicle differential behavior.
type Differential struct {
	FrontBias float64 `json:"diffFrontBias"`
	FrontLock float64 `json:"diffFrontLock"`
	RearLock  float64 `json:"diffRearLock"`
}

// NewDifferentialSpec returns a Differential with default torque bias and axle lock ratios.
func NewDifferentialSpec() *Differential {
	return &Differential{
		FrontBias: 0.35,
		FrontLock: 0.25,
		RearLock:  0.65,
	}
}

// WheelSpec defines wheel geometry, suspension, tire friction, braking, and axle role settings for vehicle simulation.
type WheelSpec struct {
	Radius         float64 `json:"radius"`
	RestLen        float64 `json:"restLen"`
	MaxTravel      float64 `json:"maxTravel"`
	Stiffness      float64 `json:"stiffness"`
	DampComp       float64 `json:"dampComp"`
	DampReb        float64 `json:"dampReb"`
	Grip           float64 `json:"grip"`
	CornerStiff    float64 `json:"cornerStiff"`
	BrakeBias      float64 `json:"brakeBias"`
	MaxBrakeTorque float64 `json:"maxBrakeTorque"`
	IsFront        bool    `json:"isFront"`
	IsLeft         bool    `json:"isLeft"`
	IsSteerable    bool    `json:"isSteerable"`
	IsDrive        bool    `json:"isDrive"`
	Axle           int     `json:"axle"`
	HasHandbrake   bool    `json:"hasHandbrake"`

	// Tire friction model parameters (Pacejka Magic Formula B/C/E for longitudinal slip).
	PacejkaBLong float64 `json:"pacejkaBLong"`
	PacejkaCLong float64 `json:"pacejkaCLong"`
	PacejkaELong float64 `json:"pacejkaELong"`
	PacejkaCLat  float64 `json:"pacejkaCLat"`
	PacejkaELat  float64 `json:"pacejkaELat"`

	// Vertical load sensitivity attenuation factor for friction force.
	LoadSensitivity float64 `json:"loadSensitivity"`
	// Reference normal load Fn0 (N) used for load sensitivity normalization.
	ReferenceLoad float64 `json:"referenceLoad"`
	// Maximum wheel drop distance when no ground contact is found.
	MaxDropDist float64 `json:"maxDropDist"`
	// Minimum suspension compression maintained when computing target wheel hit distance.
	MinCompression float64 `json:"minCompression"`
	// Nyquist lateral force stability cap gain at full longitudinal speed.
	NyquistLatGain float64 `json:"nyquistLatGain"`
	// Nyquist longitudinal force stability cap gain.
	NyquistLongGain float64 `json:"nyquistLongGain"`
}

// NewWheelSpec returns a WheelSpec initialized with default suspension, tire, and friction settings.
func NewWheelSpec() *WheelSpec {
	return &WheelSpec{
		Radius:         2.5,   // Wheels (scaled for medikit size)
		RestLen:        4.5,   // Suspension rest length (derived: wheelRadius 2.5 + |downDist| 2.0 = 4.5)
		MaxTravel:      5.0,   // Suspension travel (increased for medikits, ground is ~38 units below mount point)
		Stiffness:      32000, // Spring stiffness
		DampComp:       2800,  // Bump damping
		DampReb:        4200,  // Rebound damping
		Grip:           100.0, // Tire friction (increased drastically: friction circle was clamping engine force from 400000 to ~5000)
		CornerStiff:    500.0, // Cornering stiffness (reduced for medikit scale)
		BrakeBias:      0.5,
		MaxBrakeTorque: 350000.0,
		IsFront:        false,
		IsLeft:         false,
		IsSteerable:    false,
		IsDrive:        false,

		PacejkaBLong: 10.0,
		PacejkaCLong: 1.65,
		PacejkaELong: 0.97,
		PacejkaCLat:  1.35,
		PacejkaELat:  0.25,

		LoadSensitivity: 0.08,
		ReferenceLoad:   4000.0,
		MaxDropDist:     500.0,
		MinCompression:  0.2,
		NyquistLatGain:  12000.0,
		NyquistLongGain: 375.0,
	}
}

// Setup assigns drive, steering, position, handbrake, brake bias, and axle settings for the wheel.
func (v *WheelSpec) Setup(isDrive, isSteerable, isFront, isLeft, hasHandbrake bool, brakeBias float64, axle int) {
	v.IsDrive = isDrive
	v.IsSteerable = isSteerable
	v.IsFront = isFront
	v.IsLeft = isLeft
	v.HasHandbrake = hasHandbrake
	v.BrakeBias = brakeBias
	v.Axle = axle
}

// VehicleSpec defines tunable physical and control parameters for a drivable vehicle.
// It groups wheel, drivetrain, braking, steering, and stability settings used by vehicle simulation.
type VehicleSpec struct {
	MaxSpeed             float64      `json:"maxSpeed"`
	MaxSteerAngle        float64      `json:"maxSteerAngle"`
	FrictionSlip         float64      `json:"frictionSlip"`
	AntiRollBarStiffness float64      `json:"antiRollBarStiffness"`
	DownforceCoeff       float64      `json:"downforceCoeff"`
	WheelHalfWidthScale  float64      `json:"wheelHalfWidthScale"`
	WheelFrontDistScale  float64      `json:"wheelFrontDistScale"`
	WheelRearDistScale   float64      `json:"wheelRearDistScale"`
	WheelDownDist        float64      `json:"wheelDownDist"`
	AxleCount            int          `json:"axleCount"`
	Wheels               []*WheelSpec `json:"wheels"`

	// Drivetrain gearing: per-gear speed thresholds, torque multipliers, and kinematic ratios.
	//GearTopFractions []float64 `json:"gearTopFractions"`
	//GearTorqueMults  []float64 `json:"gearTorqueMults"`
	//GearRatios       []float64 `json:"gearRatios"`
	//ReverseRatio     float64   `json:"reverseRatio"`
	//FinalDrive       float64   `json:"finalDrive"`

	// Input smoothing slew rates (per second) for drive and steer.
	DriveSlewRate float64 `json:"driveSlewRate"`
	SteerSlewRate float64 `json:"steerSlewRate"`

	// Reverse assist: backward speed threshold and torque ratio for brake-to-reverse transition.
	ReverseEngageSpeed float64 `json:"reverseEngageSpeed"`
	ReverseTorqueRatio float64 `json:"reverseTorqueRatio"`
	// Backward speed threshold above which throttle applies service brakes first.
	BackwardBrakeSpeed float64 `json:"backwardBrakeSpeed"`

	// Downforce speed-squared threshold below which aerodynamic downforce is not applied.
	DownforceSpeedSqThreshold float64 `json:"downforceSpeedSqThreshold"`

	// Angular velocity caps during extreme maneuvers.
	MaxTiltVel float64 `json:"maxTiltVel"`
	MaxYawVel  float64 `json:"maxYawVel"`

	Engine       *EngineSpec
	Transmission *TransmissionSpec
	Differential *Differential
}

// NewVehicleDefault returns a vehicle specification initialized with default drivetrain, handling, and wheel settings.
func NewVehicleDefault() *VehicleSpec {
	v := &VehicleSpec{
		FrictionSlip:         2.0,
		MaxSpeed:             5000.0,
		MaxSteerAngle:        math.Pi * 0.18,
		AntiRollBarStiffness: 8000.0,
		DownforceCoeff:       0.25,
		Wheels:               make([]*WheelSpec, 4),
		WheelHalfWidthScale:  0.4,
		WheelDownDist:        2.0,
		WheelFrontDistScale:  0.3,
		WheelRearDistScale:   0.3,
		AxleCount:            2,

		DriveSlewRate:             5.0,
		SteerSlewRate:             10.0,
		ReverseEngageSpeed:        2.0,
		ReverseTorqueRatio:        0.65,
		BackwardBrakeSpeed:        -8.0,
		DownforceSpeedSqThreshold: 25.0,

		MaxTiltVel: 8.0,
		MaxYawVel:  10.0,
	}

	v.Engine = NewEngineSpec()
	v.Transmission = NewTransmissionSpec()
	v.Differential = NewDifferentialSpec()

	for i := range v.Wheels {
		v.Wheels[i] = NewWheelSpec()
	}
	//FRONT
	v.Wheels[0].Setup(false, true, true, true, false, 0.6, 0)
	v.Wheels[1].Setup(false, true, true, false, false, 0.6, 0)
	//REAR
	v.Wheels[2].Setup(true, false, false, true, true, 0.4, 1)
	v.Wheels[3].Setup(true, false, false, false, true, 0.4, 1)
	return v
}

// NewConfigVehicle creates a vehicle Thing with the given ID, position, angle, mass, and default vehicle settings.
func NewConfigVehicle(id string, pos geometry.XYZ, angle float64, mass float64) *Thing {
	th := NewConfigThing(id, pos, angle, ThingVehicleDef, mass, 0.4, 0.6, 0.0)
	th.Vehicle = NewVehicleDefault()
	return th
}
