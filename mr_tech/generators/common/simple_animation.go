package common

import (
	"math/rand"

	"github.com/markel1974/godoom/mr_tech/config"
)

type SimpleAnimation struct {
	animations              *config.Actions
	lastAnimation           []int
	activeAnimation         config.EnemyState
	actions                 *config.Actions
	animationDurationFrames int
	self                    config.IThingConfig
}

func NewSimpleAnimation(self config.IThingConfig, actions *config.Actions) *SimpleAnimation {
	e := &SimpleAnimation{
		self:            self,
		animations:      nil,
		lastAnimation:   make([]int, config.EnemyStateLast),
		activeAnimation: config.EnemyStateUnknown,
		actions:         actions,
	}
	for i := range e.lastAnimation {
		e.lastAnimation[i] = -1
	}
	//e.SetState(config.EnemyStateWalk)
	return e
}

// SetState updates the enemy's current state and triggers the corresponding animation unless the state is unchanged or dead.
func (e *SimpleAnimation) SetState(state config.EnemyState) int {
	if e.activeAnimation == state {
		return e.animationDurationFrames
	}
	if e.activeAnimation == config.EnemyStateDead {
		return 0
	}
	if state == config.EnemyStateDead {
		e.self.SetRagdollMode()
		entity := e.self.GetEntity()
		if entity.KeepUpright() {
			if e.HasState(state) {
				// Models with keyframed death animations or sprites flatten internally;
				// disabling KeepUpright on them would double-rotate them on the floor.
				entity.LockUpright()
			} else {
				entity.SetKeepUpright(false)
			}
		}

		entity.SetOnGround(false)
		entity.WakeUp()
		e.self.SetMaxStep(0)
		//fmt.Println("No animations for state:", e.self.GetId(), state)
	}
	if !e.HasState(state) {
		if state == config.EnemyStateDead {
			e.activeAnimation = state
			//e.self.VerticesSetRagdoll()
			//e.self.GetEntity().SetKeepUpright(false)
			//e.self.SetMaxStep(0)
		}
		//fmt.Println("No animations for state:", e.self.GetId(), state)
		return 0
	}
	durationFrames, _, ok := e.play(state, e.actions.Content[state])
	if !ok {
		return 0
	}
	e.activeAnimation = state
	e.animationDurationFrames = durationFrames
	//fmt.Println("State changed to:", e.self.GetId(), state, action)
	return durationFrames
}

// playAnimation selects an animation and returns its duration in frames.
func (e *SimpleAnimation) play(category config.EnemyState, eAnim *config.EnemyAnimation) (int, int, bool) {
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

// hasAnimationState checks if a specific animation state is defined and valid for the enemy's animation configuration.
func (e *SimpleAnimation) HasState(state config.EnemyState) bool {
	if e.actions == nil || e.actions.Content[state] == nil || len(e.actions.Content[state].Indices) == 0 {
		return false
	}
	return true
}
