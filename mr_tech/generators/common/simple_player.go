package common

import (
	"fmt"

	"github.com/markel1974/godoom/mr_tech/config"
)

// Player represents an entity in the system capable of interacting with other entities and responding to collisions.
type Player struct {
	self       config.IThingConfig
	animations *config.Actions
}

// NewPlayer creates and returns a pointer to a new instance of Player.
func NewPlayer(config *config.Player) *Player {
	player := &Player{
		animations: nil,
	}
	config.OnBind = player.OnBind
	config.OnCollision = player.OnCollision
	config.OnImpact = player.OnImpact
	return player
}

// OnBind associates the Player instance with a given configuration, enabling interaction logic and behavior assignment.
func (e *Player) OnBind(self config.IThingConfig) {
	e.self = self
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

func (e *Player) OnImpact(other config.IThingConfig, id string, force, closestDist, dirX, dirY, dirZ float64) {
	fmt.Println("Player IMPACT!!!!")
}

/*
// hasAnimationState checks if a specific animation state is defined and valid for the enemy's animation configuration.
func (e *Player) hasAnimationState(state config.EnemyState) bool {
	if e.animations == nil || e.animations.Content[state] == nil || len(e.animations.Content[state].Indices) == 0 {
		return false
	}
	return true
}

// setState updates the enemy's current state and triggers the corresponding animation unless the state is unchanged or dead.
func (e *Player) setAnimationState(state config.EnemyState) int {
	if !e.hasAnimationState(state) {
		//fmt.Println("No animations for state:", e.self.GetId(), state)
		return 0
	}
	durationFrames, _, ok := e.playAnimation(state, e.animations.Content[state])
	if !ok {
		return 0
	}
	e.activeAnimation = state
	e.animationDurationFrames = durationFrames
	//fmt.Println("State changed to:", e.self.GetId(), state, action)
	return durationFrames
}


// playAnimation selects an animation and returns its duration in frames.
func (e *Player) playAnimation(category config.EnemyState, eAnim *config.EnemyAnimation) (int, int, bool) {
	chooseAnimation := func(state config.EnemyState, animations *config.EnemyAnimation) (int, int, bool) {
		if len(animations.Indices) == 0 {
			//fmt.Println("No animations for state:", e.self.GetId(), state)
			return 0, 0, false
		}
		if len(animations.Indices) == 1 {
			duration := 0
			if len(animations.Duration) > 0 {
				duration = animations.Duration[0]
			}
			e.lastAnimation[state] = animations.Indices[0]
			return animations.Indices[0], duration, true
		}
		last := e.lastAnimation[state]
		hasLast := last >= 0

		// Conta le animazioni candidate, escludendo l'ultima scelta.
		candidateCount := 0
		for _, idx := range animations.Indices {
			if hasLast && idx == last {
				continue
			}
			candidateCount++
		}
		// Se sono tutte uguali all'ultima scelta, usa la prima posizione.
		if candidateCount == 0 {
			e.lastAnimation[state] = animations.Indices[0]
			duration := 0
			if len(animations.Duration) > 0 {
				duration = animations.Duration[0]
			}
			return animations.Indices[0], duration, true
		}
		target := rand.Intn(candidateCount)
		for pos, idx := range animations.Indices {
			if hasLast && idx == last {
				continue
			}
			if target == 0 {
				duration := 0
				if pos < len(animations.Duration) {
					duration = animations.Duration[pos]
				}
				e.lastAnimation[state] = idx
				return idx, duration, true
			}
			target--
		}
		return 0, 0, false
	}

	action, durationFrames, ok := chooseAnimation(category, eAnim)
	if !ok {
		return 0, 0, false
	}
	e.self.SetAction(action)
	return durationFrames, action, true
}

*/
