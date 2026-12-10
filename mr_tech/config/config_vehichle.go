package config

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/geometry"
)

// DriveType identifies the drivetrain configuration used by a vehicle.
type DriveType int

// DriveType values identify a vehicle's drivetrain layout.
const (
	DriveRearWheel  DriveType = iota // RWD: classic 1930s-1950s Mafia cars
	DriveFrontWheel                  // FWD: modern compact cars
	DriveAllWheel                    // AWD / 4WD: trucks and military jeeps
)

// WheelSpec defines the physical and configuration parameters for a vehicle wheel.
type WheelSpec struct {
	Radius       float64 `json:"radius"`
	RestLen      float64 `json:"restLen"`
	MaxTravel    float64 `json:"maxTravel"`
	Stiffness    float64 `json:"stiffness"`
	DampComp     float64 `json:"dampComp"`
	DampReb      float64 `json:"dampReb"`
	Grip         float64 `json:"grip"`
	CornerStiff  float64 `json:"cornerStiff"`
	BrakeBias    float64 `json:"brakeBias"`
	IsFront      bool    `json:"isFront"`
	IsLeft       bool    `json:"isLeft"`
	IsSteerable  bool    `json:"isSteerable"`
	IsDrive      bool    `json:"isDrive"`
	Axel         int     `json:"axel"`
	HasHandbrake bool    `json:"hasHandbrake"`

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

// NewWheelSpec returns a WheelSpec initialized with default suspension, tire, braking, and role settings.
func NewWheelSpec() *WheelSpec {
	return &WheelSpec{
		Radius:      2.5,   // Wheels (scaled for medikit size)
		RestLen:     4.5,   // Suspension rest length (derived: wheelRadius 2.5 + |downDist| 2.0 = 4.5)
		MaxTravel:   5.0,   // Suspension travel (increased for medikits, ground is ~38 units below mount point)
		Stiffness:   32000, // Spring stiffness
		DampComp:    2800,  // Bump damping
		DampReb:     4200,  // Rebound damping
		Grip:        100.0, // Tire friction (increased drastically: friction circle was clamping engine force from 400000 to ~5000)
		CornerStiff: 500.0, // Cornering stiffness (reduced for medikit scale)
		BrakeBias:   0.5,
		IsFront:     false,
		IsLeft:      false,
		IsSteerable: false,
		IsDrive:     false,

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

// Setup configures the wheel's drive, steering, position, brake bias, and axle assignment.
func (v *WheelSpec) Setup(isDrive, isSteerable, isFront, isLeft, hasHandbrake bool, brakeBias float64, axel int) {
	v.IsDrive = isDrive
	v.IsSteerable = isSteerable
	v.IsFront = isFront
	v.IsLeft = isLeft
	v.HasHandbrake = hasHandbrake
	v.BrakeBias = brakeBias
	v.Axel = axel
}

// VehicleSpec defines physical and handling parameters for a drivable vehicle, including wheel specifications.
type VehicleSpec struct {
	MaxEngineTorque      float64      `json:"maxEngineTorque"`
	MaxBrakeTorque       float64      `json:"maxBrakeTorque"`
	MaxSpeed             float64      `json:"maxSpeed"`
	MaxSteerAngle        float64      `json:"maxSteerAngle"`
	FrictionSlip         float64      `json:"frictionSlip"`
	AntiRollBarStiffness float64      `json:"antiRollBarStiffness"`
	DownforceCoeff       float64      `json:"downforceCoeff"`
	WheelHalfWidthScale  float64      `json:"wheelHalfWidthScale"`
	WheelFrontDistScale  float64      `json:"wheelFrontDistScale"`
	WheelRearDistScale   float64      `json:"wheelRearDistScale"`
	WheelDownDist        float64      `json:"wheelDownDist"`
	Wheels               []*WheelSpec `json:"wheels"`

	// Drivetrain gearing: per-gear speed thresholds, torque multipliers, and kinematic ratios.
	GearTopFractions []float64 `json:"gearTopFractions"`
	GearTorqueMults  []float64 `json:"gearTorqueMults"`
	GearRatios       []float64 `json:"gearRatios"`
	ReverseRatio     float64   `json:"reverseRatio"`
	FinalDrive       float64   `json:"finalDrive"`

	// Differential: front torque bias and front/rear axle lock ratios [0..1].
	DiffFrontBias float64 `json:"diffFrontBias"`
	DiffFrontLock float64 `json:"diffFrontLock"`
	DiffRearLock  float64 `json:"diffRearLock"`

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

	// Engine crankshaft parameters.
	EngineIdleRPM    float64 `json:"engineIdleRPM"`
	EngineInertia    float64 `json:"engineInertia"`
	EngineRedlineRPM float64 `json:"engineRedlineRPM"`
	EngineRevLimit   float64 `json:"engineRevLimit"`
	EngineBrakeCoeff float64 `json:"engineBrakeCoeff"`
}

// NewVehicleDefault creates a VehicleSpec with default vehicle tuning and four configured wheel specs.
func NewVehicleDefault() *VehicleSpec {
	v := &VehicleSpec{
		FrictionSlip:         2.0,
		MaxEngineTorque:      120000.0,
		MaxBrakeTorque:       350000.0,
		MaxSpeed:             5000.0,
		MaxSteerAngle:        math.Pi * 0.18,
		AntiRollBarStiffness: 8000.0,
		DownforceCoeff:       0.25,
		Wheels:               make([]*WheelSpec, 4),
		WheelHalfWidthScale:  0.4,
		WheelDownDist:        2.0,
		WheelFrontDistScale:  0.3,
		WheelRearDistScale:   0.3,

		GearTopFractions: []float64{0.20, 0.55, 1.00},
		GearTorqueMults:  []float64{3.2, 2.0, 1.0},
		GearRatios:       []float64{4.5, 2.5, 1.2},
		ReverseRatio:     3.45,
		FinalDrive:       3.55,

		DiffFrontBias: 0.35,
		DiffFrontLock: 0.25,
		DiffRearLock:  0.65,

		DriveSlewRate:             5.0,
		SteerSlewRate:             10.0,
		ReverseEngageSpeed:        2.0,
		ReverseTorqueRatio:        0.65,
		BackwardBrakeSpeed:        -8.0,
		DownforceSpeedSqThreshold: 25.0,

		MaxTiltVel: 8.0,
		MaxYawVel:  10.0,

		EngineIdleRPM:    800.0,
		EngineInertia:    0.08,
		EngineRedlineRPM: 7000.0,
		EngineRevLimit:   6850.0,
		EngineBrakeCoeff: 0.12,
	}
	for i := range v.Wheels {
		v.Wheels[i] = NewWheelSpec()
	}
	//FRONT
	v.Wheels[0].Setup(false, true, true, true, true, 0.6, 0)
	v.Wheels[1].Setup(false, true, true, false, true, 0.6, 0)
	//REAR
	v.Wheels[2].Setup(true, false, false, true, false, 0.4, 1)
	v.Wheels[3].Setup(true, false, false, false, false, 0.4, 1)
	return v
}

// NewConfigVehicle creates a vehicle Thing with the given ID, position, angle, mass, and default vehicle settings.
func NewConfigVehicle(id string, pos geometry.XYZ, angle float64, mass float64) *Thing {
	th := NewConfigThing(id, pos, angle, ThingVehicleDef, mass, 0.4, 0.6, 0.0)
	th.Vehicle = NewVehicleDefault()
	return th
}
