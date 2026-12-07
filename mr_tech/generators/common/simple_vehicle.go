package common

import (
	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
)

// Vehicle represents a driveable vehicle entity.
type Vehicle struct {
	*config.Thing
	self config.IThingConfig
}

// NewVehicle creates a Vehicle and registers its bind, collision, and impact handlers.
func NewVehicle(classname string, pos geometry.XYZ, angle float64, mass float64) *Vehicle {
	return NewVehicleFromConfig(config.NewConfigVehicle(classname, pos, angle, mass))
}

// NewVehicleFromConfig wraps an existing vehicle Thing configuration.
func NewVehicleFromConfig(cfgThing *config.Thing) *Vehicle {
	v := &Vehicle{Thing: cfgThing}
	cfgThing.OnBind = v.OnBind
	cfgThing.OnCollision = v.OnCollision
	cfgThing.OnImpact = v.OnImpact
	return v
}

// OnBind stores the bound thing configuration for later vehicle behavior callbacks.
func (v *Vehicle) OnBind(self config.IThingConfig) {
	v.self = self
}

// OnCollision handles a collision with another thing and receives the impact energy.
func (v *Vehicle) OnCollision(other config.IThingConfig, impactEnergy float64) {
	// Vehicle collision logic can be added here if needed.
}

// OnImpact handles impact notifications for the vehicle.
func (v *Vehicle) OnImpact(other config.IThingConfig, id string, force, closestDist, dirX, dirY, dirZ float64) {
	// Vehicle impact logic can be added here if needed.
}