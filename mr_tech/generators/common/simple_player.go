package common

import (
	"fmt"

	"github.com/markel1974/godoom/mr_tech/config"
)

// Player represents an entity in the system capable of interacting with other entities and responding to collisions.
type Player struct {
	self      config.IThingConfig
	health    int
	animation *SimpleAnimation
	actions   *config.Actions
}

// NewPlayer creates and returns a pointer to a new instance of Player.
func NewPlayer(cfg *config.Player) *Player {
	p := &Player{
		health:  100,
		actions: cfg.Actions,
	}

	cfg.OnBind = p.OnBind
	cfg.OnCollision = p.OnCollision
	cfg.OnImpact = p.OnImpact

	return p
}

// OnBind associates the Player instance with a given configuration, enabling interaction logic and behavior assignment.
func (e *Player) OnBind(self config.IThingConfig) {
	e.self = self
	e.animation = NewSimpleAnimation(self, e.actions)
	if e.animation.HasState(config.EnemyStateWalk) {
		e.animation.SetState(config.EnemyStateWalk)
	} else {
		e.animation.SetState(config.EnemyStateRun)
	}
}

// OnCollision handles collision events between the player and another object, identified by their configurations.
func (e *Player) OnCollision(other config.IThingConfig, impactEnergy float64) {
	//otherId := "UNKNOWN"
	//if other != nil {
	//	otherId = other.GetId()
	//}
	//fmt.Println("Player.OnCollision:", self.GetId(), otherId)
	/*
		selfEntity := e.self.GetEntity()
		impactEnergy := selfEntity.ComputeKineticImpact(other.GetEntity())
		if impactEnergy > 1000 {
			fmt.Println("player high impact energy:", impactEnergy)
		}
	*/
}

// OnImpact handles an impact event with another entity, including force, distance, and direction details.
func (e *Player) OnImpact(other config.IThingConfig, id string, force, closestDist, dirX, dirY, dirZ float64) {
	fmt.Println("Player IMPACT!!!!")
}

// SetState updates the player's animation to the specified enemy state.
func (e *Player) SetState(state config.EnemyState) {
	e.animation.SetState(state)
}

// HasState reports whether the player's animation supports the specified state.
func (e *Player) HasState(state config.EnemyState) bool {
	return e.animation.HasState(state)
}
