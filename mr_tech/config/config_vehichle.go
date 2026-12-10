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
	Radius      float64 `json:"radius"`
	RestLen     float64 `json:"restLen"`
	MaxTravel   float64 `json:"maxTravel"`
	Stiffness   float64 `json:"stiffness"`
	DampComp    float64 `json:"dampComp"`
	DampReb     float64 `json:"dampReb"`
	Grip        float64 `json:"grip"`
	CornerStiff float64 `json:"cornerStiff"`
	BrakeBias   float64 `json:"brakeBias"`
	IsFront     bool    `json:"isFront"`
	IsLeft      bool    `json:"isLeft"`
	IsSteerable bool    `json:"isSteerable"`
	IsDrive     bool    `json:"isDrive"`
	Axel        int     `json:"axel"`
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
	}
}

// Setup configures the wheel's drive, steering, position, brake bias, and axle assignment.
func (v *WheelSpec) Setup(isDrive, isSteerable, isFront, isLeft bool, brakeBias float64, axel int) {
	v.IsDrive = isDrive
	v.IsSteerable = isSteerable
	v.IsFront = isFront
	v.IsLeft = isLeft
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
	}
	for i := range v.Wheels {
		v.Wheels[i] = NewWheelSpec()
	}
	//FRONT
	v.Wheels[0].Setup(false, true, true, true, 0.6, 0)
	v.Wheels[1].Setup(false, true, true, false, 0.6, 0)
	//REAR
	v.Wheels[2].Setup(true, false, false, true, 0.4, 1)
	v.Wheels[3].Setup(true, false, false, false, 0.4, 1)
	return v
}

// NewConfigVehicle creates a vehicle Thing with the given ID, position, angle, mass, and default vehicle settings.
func NewConfigVehicle(id string, pos geometry.XYZ, angle float64, mass float64) *Thing {
	th := NewConfigThing(id, pos, angle, ThingVehicleDef, mass, 0.4, 0.6, 0.0)
	th.Vehicle = NewVehicleDefault()
	return th
}
