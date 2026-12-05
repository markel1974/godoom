package vertices_multi_element_3d

import (
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/ithing"
	"github.com/markel1974/godoom/mr_tech/model/vertices"
	"github.com/markel1974/godoom/mr_tech/model/vertices/vertices_element_3d"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
)

// Part adapts one skeletal segment (Vertices3DEntry) as a standalone IVertices backed by its own Volume and Solver.
// While attached to its owner it tracks keyframe/tag poses kinematically; on detach or ragdoll it switches directly to 6-DoF rigid physics.
type Part struct {
	parent      *MultiElement3D
	thing       ithing.IThing
	entry       *vertices_element_3d.Element3D
	partIdx     int
	solver      *collisions.Solver
	groupID     uint64
	physicsFree bool
}

// NewPart creates an IVertices wrapper for segment partIdx of parent.
func NewPart(parent *MultiElement3D, entry *vertices_element_3d.Element3D, partIdx int, collisionGroup uint64) *Part {
	v := &Part{
		parent:  parent,
		entry:   entry,
		partIdx: partIdx,
		solver:  entry.GetSolver(),
		groupID: collisionGroup,
	}

	return v
}

// Setup binds the segment's Volume Solver to thing and places it in kinematic attached mode.
func (v *Part) Setup(thing ithing.IThing) error {
	v.thing = thing
	if err := v.entry.Setup(v.thing); err != nil {
		return err
	}
	v.solver = v.entry.GetSolver()
	ent := v.solver.GetEntity()
	ent.SetKeepUpright(false)
	ent.SetKinematic(true)
	v.solver.SetMaxStep(0.0)
	v.solver.SetCollisionGroup(v.groupID)
	v.solver.GetCage().SetApplied()
	return nil
}

// IsMultiPart reports whether this standalone part is a multipart aggregate.
func (v *Part) PartIsMulti() bool {
	return false
}

// HasParent reports whether this part is associated with a parent owner.
func (v *Part) PartHasParent() bool {
	return true
}

// PartRoot returns the owning thing of the parent MultiElement3D.
func (v *Part) PartRoot() ithing.IThing {
	if v.parent == nil {
		return nil
	}
	return v.parent.PartRoot()
}

// IsPhysicsFree reports whether this segment has transitioned from kinematic animation to autonomous 6-DoF physics.
func (v *Part) IsPhysicsFree() bool {
	return v.physicsFree
}

// ReleasePhysics transitions this segment in-place to autonomous 6-DoF rigid-body simulation.
func (v *Part) ReleasePhysics(collisionGroup uint64, vx, vy, vz, wx, wy, wz float64) {
	ent := v.solver.GetEntity()
	cx, cy, cz := ent.GetCenter()
	qx, qy, qz, qw := ent.GetQRotation().Get()

	v.entry.FreezeCurrentFrame()
	v.entry.SyncSolverToCurrentFrame()

	v.physicsFree = true
	ent.SetKinematic(false)
	ent.SetKeepUpright(false)
	v.solver.SetMaxStep(0.0)
	v.solver.SetCanSleep(true)
	v.solver.SetCollisionGroup(collisionGroup)
	ent.MoveCenterTo(cx, cy, cz)
	ent.SetRotationQuaternion(qx, qy, qz, qw)
	ent.SetV(vx, vy, vz)
	ent.SetAngularVelocity(wx, wy, wz)
	if v.parent != nil && v.parent.ent != nil && v.solver != nil && v.solver.GetCage() != nil {
		ox, oy, oz := v.parent.ent.GetCenter()
		v.solver.GetCage().SetSpawnOrigin(ox, oy, oz)
	}
	v.entry.UnsetLastRolVolA()
	v.entry.CompileDetached()
	v.UpdateAABB()
}

// Compile updates the owner animation pose when attached, or rotates the frozen rigid mesh when detached/ragdoll.
func (v *Part) Compile(tick uint64) bool {
	if v.physicsFree {
		v.entry.CompileDetached()
		v.UpdateAABB()
		return false
	}
	v.parent.Compile(tick)
	return false
}

// UpdateAABB updates the part's world-space bounding box from its current entity center and entry bounds.
func (v *Part) UpdateAABB() {
	ent := v.solver.GetEntity()
	cx, cy, cz := ent.GetCenter()
	entryMinX, entryMinY, entryMinZ, entryMaxX, entryMaxY, entryMaxZ := v.entry.GetMinMax()
	ent.GetAABB().Rebuild(cx+entryMinX, cy+entryMinY, cz+entryMinZ, cx+entryMaxX, cy+entryMaxY, cz+entryMaxZ)
}

// GetAABB returns this segment's current world-space bounding box.
func (v *Part) GetAABB() *aabb.AABB {
	ent := v.solver.GetEntity()
	return ent.GetAABB()
}

// Translate shifts the part AABB by the specified displacement.
func (v *Part) Translate(dx, dy, dz float64) {
}

// GetSolver returns this segment's dedicated collision solver.
func (v *Part) GetSolver() *collisions.Solver {
	return v.solver
}

// PartPrepare prepares the multi-element 3D object for part-based processing.
func (v *Part) PartPrepare() {
}

// PartFinalize invalidates the compiled state and recompiles the multi-element with the current tick.
func (v *Part) PartFinalize() {
}

// PartSetup is a no-op for a standalone segment because it does not expose nested parts to initialize.
func (v *Part) PartSetup(idx int, thing ithing.IThing) {
}

// PartLen returns the number of child parts exposed by this part.
func (v *Part) PartLen() int {
	return 0
}

// PartAt returns the child part at idx, or nil because a Part has no nested parts.
func (v *Part) PartAt(idx int) ithing.IThing {
	return nil
}

// PartVerticesAt returns the child vertices at idx, or nil because a Part has no nested vertices.
func (v *Part) PartVerticesAt(idx int) ithing.IVertices {
	return nil
}

// PartBind is a no-op for a standalone segment because it has no child joints to bind.
func (v *Part) PartBind(jc *collisions.JointConstraint, canDetach bool, breakThreshold float64) {
}

// PartRelease is a no-op for a standalone segment because release is handled by its owning model.
func (v *Part) PartRelease() {
}

// PartImpact forwards an emerging impact event on this attached segment to its owning model's joint chain.
func (v *Part) PartImpact(force, dirX, dirY, dirZ float64) {
	if v.physicsFree {
		return
	}
	v.parent.HandlePartImpact(v.partIdx, force, dirX, dirY, dirZ)
}

// PartSyncAttached is a no-op for a standalone segment with no child parts.
func (v *Part) PartSyncAttached() {
}

// QueryOverlaps queries face overlaps against the segment's current centered collision volume.
func (v *Part) QueryOverlaps(object aabb.IObject, callback func(object aabb.IObject) bool) {
	v.entry.QueryOverlaps(object, callback)
}

// GetUIFaces returns this segment's render faces and interpolation weight.
func (v *Part) GetUIFaces() (*volumes.Faces, *volumes.Faces, float64, float64) {
	if v.physicsFree {
		faces := v.entry.GetFacesA()
		return faces, faces, 0.0, vertices.RenderModeModel3D
	}
	return v.entry.GetFacesA(), v.entry.GetFacesB(), v.entry.GetLerpT(), vertices.RenderModeModel3D
}

// GetRigidFaces delegates to the underlying Element3D entry for non-morphing sub-parts.
func (v *Part) GetRigidFaces() *volumes.Faces {
	if v.physicsFree {
		return v.entry.GetRigidFaces()
	}
	if v.entry.GetLerpT() == 0 {
		return v.entry.GetRigidFaces()
	}
	return nil
}

// GetHash returns the segment's current render state hash matching its attached/detached pose mode.
func (v *Part) GetHash() uint64 {
	return v.entry.GetHashForMode(v.physicsFree || v.entry.GetLerpT() == 0)
}

// SetAction delegates action selection on this entry.
func (v *Part) SetAction(idx int) {
	v.entry.SetAction(idx)
}

// SetRagdollMode is handled at the owning MultiElement3D level.
func (v *Part) SetRagdollMode() {}

// Deform applies an impulse-based deformation to this part within radius of impact.
// It returns true if the underlying entry was deformed.
func (v *Part) Deform(impact geometry.XYZ, impulse geometry.XYZ, radius float64) bool {
	return v.entry.Deform(impact, impulse, radius)
}

// DeformDent applies a dent deformation at impact along normal with the given depth and radius.
func (v *Part) DeformDent(impact geometry.XYZ, normal geometry.XYZ, depth, radius float64) bool {
	return v.entry.DeformDent(impact, normal, depth, radius)
}

// IntersectRay tests a ray against this part up to maxDist.
// IntersectRay returns the hit distance, hit point, and whether an intersection was found.
func (v *Part) IntersectRay(oX, oY, oZ, dirX, dirY, dirZ, maxDist float64) (float64, geometry.XYZ, bool) {
	return v.entry.IntersectRay(oX, oY, oZ, dirX, dirY, dirZ, maxDist)
}
