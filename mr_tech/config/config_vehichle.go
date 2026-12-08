package config

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/geometry"
)

type DriveType int

const (
	DriveRearWheel  DriveType = iota // RWD: classic 1930s-1950s Mafia cars
	DriveFrontWheel                  // FWD: modern compact cars
	DriveAllWheel                    // AWD / 4WD: trucks and military jeeps
)

type WheelSpec struct {
	Radius      float64 `json:"radius"`
	RestLen     float64 `json:"restLen"`
	MaxTravel   float64 `json:"maxTravel"`
	Stiffness   float64 `json:"stiffness"`
	DampComp    float64 `json:"dampComp"`
	DampReb     float64 `json:"dampReb"`
	Grip        float64 `json:"grip"`
	CornerStiff float64 `json:"cornerStiff"`
	IsFront     bool    `json:"isFront"`
	IsLeft      bool    `json:"isLeft"`
	IsSteerable bool    `json:"isSteerable"`
	IsDrive     bool    `json:"isDrive"`
}

func NewWheelSpec() *WheelSpec {
	return &WheelSpec{
		Radius:      2.5,   // Wheels (scaled for medikit size)
		RestLen:     4.5,   // Suspension rest length (derived: wheelRadius 2.5 + |downDist| 2.0 = 4.5)
		MaxTravel:   40.0,  // Suspension travel (increased for medikits, ground is ~38 units below mount point)
		Stiffness:   32000, // Spring stiffness
		DampComp:    2800,  // Bump damping
		DampReb:     4200,  // Rebound damping
		Grip:        200,   // Tire friction (increased drastically: friction circle was clamping engine force from 400000 to ~5000)
		CornerStiff: 1.0,   // Cornering stiffness (reduced for medikit scale)
		IsFront:     false,
		IsLeft:      false,
		IsSteerable: false,
		IsDrive:     false,
	}
}

// VehicleSpec defines physical and control parameters for a raycast vehicle simulation.
type VehicleSpec struct {
	DriveType DriveType `json:"driveType"`
	//WheelRadius          float64   `json:"wheelRadius"`
	//WheelWidth           float64   `json:"wheelWidth"`
	//SuspensionRest       float64   `json:"suspensionRest"`
	//SuspensionStiff      float64   `json:"suspensionStiff"`
	MaxEngineTorque      float64      `json:"maxEngineTorque"`
	MaxBrakeTorque       float64      `json:"maxBrakeTorque"`
	MaxSteerAngle        float64      `json:"maxSteerAngle"`
	FrictionSlip         float64      `json:"frictionSlip"`
	AntiRollBarStiffness float64      `json:"antiRollBarStiffness"`
	DownforceCoeff       float64      `json:"downforceCoeff"`
	Wheels               []*WheelSpec `json:"wheels"`
}

// NewVehicleDefault creates a VehicleSpec with default wheel, suspension, steering, engine, and friction settings.
func NewVehicleDefault() *VehicleSpec {
	v := &VehicleSpec{
		DriveType:            DriveRearWheel,
		FrictionSlip:         2.0,
		MaxEngineTorque:      2000000.0, //2500.0,
		MaxBrakeTorque:       3000000.0, // 4000.0,
		MaxSteerAngle:        math.Pi * 0.18,
		AntiRollBarStiffness: 8000.0,
		DownforceCoeff:       0.25,
		Wheels:               make([]*WheelSpec, 4),
	}
	for i := range v.Wheels {
		v.Wheels[i] = NewWheelSpec()
	}
	v.Wheels[0].IsFront = true
	v.Wheels[0].IsLeft = true
	v.Wheels[0].IsSteerable = true

	v.Wheels[1].IsFront = true
	v.Wheels[1].IsSteerable = true

	v.Wheels[2].IsLeft = true
	v.Wheels[2].IsDrive = true

	v.Wheels[3].IsDrive = true
	return v
}

// NewConfigVehicle creates a vehicle Thing with the given ID, position, angle, mass, and default vehicle settings.
func NewConfigVehicle(id string, pos geometry.XYZ, angle float64, mass float64) *Thing {
	th := NewConfigThing(id, pos, angle, ThingVehicleDef, mass, 0.4, 0.6, 0.0)
	th.Vehicle = NewVehicleDefault()
	return th
}
