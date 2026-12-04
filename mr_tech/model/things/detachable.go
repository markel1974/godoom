package things

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/ithing"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
)

// noopDetachedCollision ignores detached-part collision callbacks without applying any response.
func _noopDetachedCollision(other config.IThingConfig, energy float64) {}

// noopDetachedImpact ignores impact events for detached parts.
func _noopDetachedImpact(other config.IThingConfig, id string, force, closestDist, dirX, dirY, dirZ float64) {
}

// Detachable represents a thing separated from its owner with independent physical state.
type Detachable struct {
	*Base
	part           ithing.IVertices
	owner          ithing.IThing
	joint          *collisions.JointConstraint
	breakThreshold float64
	damage         float64
}

// NewDetachable creates a detached part attached to owner using the given vertices, location, and id.
func NewDetachable(things IThingHandler, owner ithing.IThing, location *volumes.Volume, id string, vertices ithing.IVertices) *Detachable {
	ent := vertices.GetSolver().GetEntity()
	cfg := config.NewConfigThing(id, geometry.XYZ{}, 0, config.ThingItemDef, ent.GetMass(), 1, 1, 0)
	//TODO MERGE ALL PARAMETERS!
	cfg.Deformable = owner.IsDeformable()
	cfg.OnCollision = _noopDetachedCollision
	cfg.OnImpact = _noopDetachedImpact

	d := &Detachable{
		Base:  NewBaseWithVertices(things, cfg, vertices),
		part:  vertices,
		owner: owner,
	}
	if err := d.Prepare(d, location); err != nil {
		panic(err)
	}
	d.SetMaxStep(0.0)
	d.solver.SetElasticCollision(d.onPartElasticCollision)
	d.solver.SetInelasticCollision(d.onPartInelasticCollision)
	return d
}

// GetThing returns the owning thing for this detached part.
func (t *Detachable) GetThing() ithing.IThing {
	return t.owner
}

// IsPhysicsFree reports whether the detached part's vertices are free from owner-controlled physics.
func (t *Detachable) IsPhysicsFree() bool {
	return t.part.IsPhysicsFree()
}

// IsSleeping reports whether the detached part is physics-free and its base entity is sleeping.
func (t *Detachable) IsSleeping() bool {
	if !t.IsPhysicsFree() {
		return false
	}
	return t.Base.IsSleeping()
}

// PartBind binds a ragdoll joint constraint and sets the damage threshold used to break it.
func (t *Detachable) PartBind(jc *collisions.JointConstraint, canDetach bool, breakThreshold float64) {
	t.things.AddJoint(jc)
	if canDetach {
		t.joint = jc
		t.breakThreshold = breakThreshold
	}
}

func (t *Detachable) PartRelease() {
	t.things.StagePart(t)
}

// applyRagdollStress accumulates force-based stress on the ragdoll joint and breaks it when the threshold is met.
func (t *Detachable) applyRagdollStress(force float64) {
	if t.joint == nil || !t.joint.IsActive() || t.breakThreshold <= 0 {
		return
	}
	stress := math.Min(force/500000.0, 1.6)
	if stress < 0.45 {
		stress = 0.45
	}
	t.damage += stress * 0.90
	if t.damage >= t.breakThreshold {
		t.joint.Break()
	}
}

// onPartElasticCollision handles elastic impacts, forwarding bound collisions and stressing free ragdoll joints.
func (t *Detachable) onPartElasticCollision(other aabb.IObject, energy float64) {
	if !t.IsPhysicsFree() && t.owner != nil {
		if b, ok := t.owner.(interface {
			onElasticCollision(other aabb.IObject, energy float64)
		}); ok {
			b.onElasticCollision(other, energy)
		}
		if oThing, ok := other.(ithing.IThing); ok {
			oEnt := oThing.GetEntity()
			if !oEnt.IsKinematic() {
				ox, oy, _ := oEnt.GetCenter()
				px, py, _ := t.GetEntity().GetCenter()
				dx, dy := px-ox, py-oy
				distSq := dx*dx + dy*dy
				if distSq > 1e-6 {
					vx, vy, _ := oEnt.GetV()
					proj := vx*dx + vy*dy
					if proj > 0 {
						invDist := 1.0 / math.Sqrt(distSq)
						nx, ny := dx*invDist, dy*invDist
						speed := proj * invDist
						ownerEnt := t.owner.GetEntity()
						mOther := oEnt.GetMass()
						mOwner := ownerEnt.GetMass()
						if mOther > 0 && mOwner > 0 {
							ratio := mOther / (mOther + mOwner)
							ovx, ovy, ovz := ownerEnt.GetV()
							curAlong := ovx*nx + ovy*ny
							targetAlong := speed * ratio
							if targetAlong > curAlong {
								dv := targetAlong - curAlong
								ownerEnt.WakeUp()
								ownerEnt.SetV(ovx+nx*dv, ovy+ny*dv, ovz)
							}
						}
					}
				}
			}
		}
		if energy >= 200.0 {
			sx, sy, sz := t.GetEntity().GetCenter()
			dx, dy, dz := 1.0, 0.0, 0.0
			if oThing, ok := other.(ithing.IThing); ok {
				ox, oy, oz := oThing.GetEntity().GetCenter()
				dx, dy, dz = sx-ox, sy-oy, sz-oz
			}
			t.part.PartImpact(energy*1000.0, dx, dy, dz)
			if t.IsPhysicsFree() {
				t.owner = nil
			}
		}
		return
	}
	if energy >= 400.0 {
		t.applyRagdollStress(energy * 1000.0)
	}
}

// onPartInelasticCollision applies ragdoll stress for high-energy inelastic collisions on physics-free part.
func (t *Detachable) onPartInelasticCollision(_ aabb.IObject, energy float64) {
	if t.IsPhysicsFree() && energy >= 400.0 {
		t.applyRagdollStress(energy * 1000.0)
	}
}

// Impact handles a hit on the detached part, forwarding it to its owner until the part becomes physics-free.
func (t *Detachable) Impact(other config.IThingConfig, id string, force, closestDist, dirX, dirY, dirZ float64) {
	if !t.IsPhysicsFree() {
		prevOwner := t.owner
		t.part.PartImpact(force, dirX, dirY, dirZ)
		if t.IsPhysicsFree() {
			t.owner = nil
		}
		if prevOwner != nil {
			prevOwner.Impact(other, id, force, closestDist, dirX, dirY, dirZ)
		}
		return
	}
	t.GetEntity().WakeUp()
	t.applyRagdollStress(force)
}

// IsEqual reports whether other is the same Detachable instance.
func (t *Detachable) IsEqual(other ithing.IThing) bool {
	if v, ok := other.(*Detachable); ok && t == v {
		return true
	}
	return false
}

// HasThinking reports whether the detached part performs autonomous thinking.
func (t *Detachable) HasThinking() bool {
	return false
}

// Jump reports whether the detached part started a jump; detached parts cannot jump.
func (t *Detachable) Jump(leapX float64, leapY float64, zFactor float64) bool {
	return false
}

// FireHitscan is a no-op for detached parts.
func (t *Detachable) FireHitscan(id string, pos geometry.XYZ, force float64, dirX, dirY, dirZ float64) {
}

// LaunchObject ignores requests to launch a throwable from a detached part.
func (t *Detachable) LaunchObject(throwableIndex int, onCollision config.CollisionFunc, onImpact config.ImpactFunc, pos geometry.XYZ, angle, pitch, speed float64) {
}

// PostMessage accepts a ThingEvent for detached parts and performs no action.
func (t *Detachable) PostMessage(ec *ithing.ThingEvent) {}

// StartLoop performs no action for detached objects.
func (t *Detachable) StartLoop() {}

// StageThinking performs no staged thinking for detached parts.
func (t *Detachable) StageThinking(playerX float64, playerY float64, playerZ float64) {}
