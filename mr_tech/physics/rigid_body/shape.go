package rigid_body

import (
	"fmt"

	"github.com/markel1974/godoom/mr_tech/physics/articulated_dynamics"
)

// Shape represents a collection of entities managed as a single shape.
type Shape struct {
	container []*Entity
	joints    *articulated_dynamics.Joints
}

// NewShape creates and returns an empty Shape.
func NewShape() *Shape {
	return &Shape{}
}

// AddEntity appends e to the shape's entity collection.
func (s *Shape) AddEntity(e *Entity) {
	s.container = append(s.container, e)
}

// RemoveEntity removes the first matching entity from the shape.
func (s *Shape) RemoveEntity(e *Entity) {
	for i, entity := range s.container {
		if entity == e {
			s.container = append(s.container[:i], s.container[i+1:]...)
			return
		}
	}
}

// JointsSetup initializes the shape's articulated joints from the provided joint configs and link hierarchy.
// JointsSetup returns an error if joints already exist, counts differ, or joint setup fails.
func (s *Shape) JointsSetup(configJoints []*articulated_dynamics.Joint, links *articulated_dynamics.Links) error {
	if s.joints != nil {
		return fmt.Errorf("joints already initialized")
	}
	if len(s.container) != len(configJoints) {
		return fmt.Errorf("number of entities and joints do not match")
	}
	s.joints = articulated_dynamics.NewJoints()
	if err := s.joints.Setup(configJoints, links); err != nil {
		return err
	}
	return nil
}

func (s *Shape) GetPartLen() int {
	return len(s.container)
}

func (s *Shape) GetPartAt(idx int) *Entity {
	return s.container[idx]
}

func (s *Shape) SyncAttachedParts() {
}
