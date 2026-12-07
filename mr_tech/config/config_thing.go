package config

import (
	"github.com/markel1974/godoom/mr_tech/geometry"
)

// ThingType defines an enumeration for the various types of objects or entities within the system.
type ThingType int

// ThingUnknownDef represents the default undefined type for a thing.
// ThingPlayerDef represents a player entity type.
// ThingEnemyDef represents an enemy entity type.
// ThingWeaponDef represents a weapon entity type.
// ThingBulletDef represents a bullet entity type.
// ThingThrowableDef represents a throwable object entity type.
// ThingKeyDef represents a key entity type.
// ThingItemDef represents a general item entity type.
// ThingHudDef represents a hud entity type.
const (
	ThingUnknownDef = ThingType(iota)
	ThingPlayerDef
	ThingEnemyDef
	ThingWeaponDef
	ThingBulletDef
	ThingThrowableDef
	ThingKeyDef
	ThingItemDef
	ThingInterfaceDef
	ThingDoorDef
	ThingPlatformDef
	ThingButtonDef
	ThingTeleportDef
	ThingVehicleDef
)

// VehicleSpec holds configuration for a driveable vehicle entity.
type VehicleSpec struct {
	WheelRadius     float64 `json:"wheelRadius"`
	WheelWidth      float64 `json:"wheelWidth"`
	SuspensionRest  float64 `json:"suspensionRest"`
	SuspensionStiff float64 `json:"suspensionStiff"`
	MaxEngineForce  float64 `json:"maxEngineForce"`
	MaxSteerAngle   float64 `json:"maxSteerAngle"`
	FrictionSlip    float64 `json:"frictionSlip"`
}

// Thing represents a game entity with physical, visual, and behavior attributes in a simulation environment.
type Thing struct {
	Id                 string       `json:"id"`
	Position           geometry.XYZ `json:"position"`
	Kind               ThingType    `json:"kind"`
	Angle              float64      `json:"angle"`
	Mass               float64      `json:"mass"`
	Restitution        float64      `json:"restitution"`
	Friction           float64      `json:"friction"`
	RestitutionCombine int          `json:"restitutionCombine"`
	FrictionCombine    int          `json:"frictionCombine"`
	Radius             float64      `json:"radius"`
	Height             float64      `json:"height"`
	Speed              float64      `json:"speed"`
	Impulse            float64      `json:"impulse"`
	Acceleration       float64      `json:"acceleration"`
	JumpForce          float64      `json:"jumpForce"`
	Pitch              float64      `json:"pitch"`
	WakeupDistance     float64      `json:"wakeupDistance"`
	GForce             float64      `json:"gForce"`
	MaxStepFactor      float64      `json:"maxStep"`
	Deformable         bool         `json:"deformable"`
	Actions            *Actions     `json:"actions"`

	MultiElement3D *Model3D      `json:"multiElement3D"`
	Element3D      *Model3DEntry `json:"element3D"`
	MultiSprite    *MultiSprite  `json:"multiSprite"`
	Sprite         *Sprite       `json:"sprite"`

	Door     *DoorSpec     `json:"door,omitempty"`
	Key      *KeySpec      `json:"key,omitempty"`
	Teleport *TeleportSpec `json:"teleport,omitempty"`
	Weapon   *WeaponSpec   `json:"weapon,omitempty"`
	Vehicle  *VehicleSpec  `json:"vehicle,omitempty"`

	OnBind      BindFunc
	OnThinking  ThinkingFunc
	OnCollision CollisionFunc
	OnImpact    ImpactFunc
}

// NewConfigThing creates and returns a new Thing instance with the specified ID, position, angle, type, and physical attributes.
func NewConfigThing(id string, pos geometry.XYZ, angle float64, kind ThingType, mass, radius, height, speed float64) *Thing {
	th := &Thing{
		Id:             id,
		Position:       pos,
		Angle:          angle,
		Kind:           kind,
		Mass:           mass,
		Radius:         radius,
		Height:         height,
		Speed:          speed,
		Acceleration:   3.0,
		MaxStepFactor:  0.0,
		Restitution:    0.0,
		Impulse:        3.0,
		WakeupDistance: 300.0,
		JumpForce:      600,
		Friction:       0.2,
		GForce:         9.8,
		Deformable:     true,
	}
	if th.Kind == ThingPlayerDef || th.Kind == ThingEnemyDef {
		th.MaxStepFactor = 0.4 //0.5
		th.Deformable = false
	}

	return th
}

// NewConfigItem creates an item Thing configuration.
func NewConfigItem(id string, pos geometry.XYZ, angle float64, mass, speed float64) *Thing {
	return NewConfigThing(id, pos, angle, ThingItemDef, mass, 0, 0, speed)
}

// NewConfigPlatform creates a platform Thing configuration.
func NewConfigPlatform(id string, pos geometry.XYZ, angle float64, mass, speed float64) *Thing {
	return NewConfigThing(id, pos, angle, ThingPlatformDef, mass, 0, 0, speed)
}

// NewConfigButton creates a button Thing configuration.
func NewConfigButton(id string, pos geometry.XYZ, angle float64, mass, speed float64) *Thing {
	return NewConfigThing(id, pos, angle, ThingButtonDef, mass, 0, 0, speed)
}

// NewConfigVehicle creates a vehicle Thing configuration with sensible defaults.
func NewConfigVehicle(id string, pos geometry.XYZ, angle float64, mass float64) *Thing {
	th := NewConfigThing(id, pos, angle, ThingVehicleDef, mass, 0.4, 0.6, 0.0)
	th.Vehicle = &VehicleSpec{
		WheelRadius:     2.5,   // Scale to match medikit size (~23 units wide)
		WheelWidth:      1.5,
		SuspensionRest:  2.0,
		SuspensionStiff: 15000.0,
		MaxEngineForce:  3000.0,
		MaxSteerAngle:   0.6,
		FrictionSlip:    2.0,
	}
	return th
}

// Scale applies the given scaling factors to the Position of the Thing by modifying its X, Y, and Z coordinates.
func (t *Thing) Scale(scale geometry.XYZ) {
	t.Position.Scale(scale)
	if t.Door != nil {
		t.Door.OpenOffset.Scale(scale)
	}
	if t.Teleport != nil {
		t.Teleport.Destination.Scale(scale)
	}
}

// Clone creates and returns a shallow copy of the Thing instance, replicating all fields and pointer references.
func (t *Thing) Clone() *Thing {
	return &Thing{
		Id:                 t.Id,
		Position:           t.Position,
		Kind:               t.Kind,
		Angle:              t.Angle,
		Mass:               t.Mass,
		Restitution:        t.Restitution,
		Friction:           t.Friction,
		RestitutionCombine: t.RestitutionCombine,
		FrictionCombine:    t.FrictionCombine,
		Radius:             t.Radius,
		Height:             t.Height,
		Speed:              t.Speed,
		Impulse:            t.Impulse,
		Acceleration:       t.Acceleration,
		JumpForce:          t.JumpForce,
		Pitch:              t.Pitch,
		WakeupDistance:     t.WakeupDistance,
		GForce:             t.GForce,
		MaxStepFactor:      t.MaxStepFactor,
		Deformable:         t.Deformable,
		MultiElement3D:     t.MultiElement3D,
		Element3D:          t.Element3D,
		MultiSprite:        t.MultiSprite,
		Sprite:             t.Sprite,
		Door:               t.Door,
		Key:                t.Key,
		Teleport:           t.Teleport,
		Weapon:             t.Weapon,
		Vehicle:            t.Vehicle,
		OnBind:             t.OnBind,
		OnThinking:         t.OnThinking,
		OnCollision:        t.OnCollision,
		OnImpact:           t.OnImpact,
	}
}
