package vertices_sprite

import (
	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/ithing"
	"github.com/markel1974/godoom/mr_tech/model/materials"
	"github.com/markel1974/godoom/mr_tech/model/vertices"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
	"github.com/markel1974/godoom/mr_tech/textures"
)

// Sprite represents sprite data backed by a source volume and a view-specific volume.
type Sprite struct {
	solver    *collisions.Solver
	owner     ithing.IThing
	ent       *rigid_body.Entity
	cfg       *config.Thing
	materials *materials.Materials
	volume    *volumes.Volume
}

// NewSprite creates a billboard-rendered vertex sprite for thing from cfg and optional sprite material.
func NewSprite(cfg *config.Thing, materials *materials.Materials) *Sprite {
	v := &Sprite{
		solver:    nil,
		ent:       nil,
		cfg:       cfg,
		materials: materials,
	}

	w := v.cfg.Radius * 2
	d := v.cfg.Height

	var material *textures.Material
	if v.cfg.Sprite != nil {
		material = v.materials.GetMaterial(v.cfg.Sprite.Material)
		if material != nil {
			material.SetCullMode(config.CullNone)
			tex := material.GetCurrentFrame()
			if tex != nil {
				w, d = tex.GetSize()
			}
		}
	}

	halfX := w * 0.5
	halfY := w * 0.5

	v.volume = volumes.NewVolumeDynamic(0, "material", "thing", v.cfg.Mass, v.cfg.Restitution, v.cfg.Friction, v.cfg.RestitutionCombine, v.cfg.FrictionCombine, v.cfg.GForce)

	// Costruzione degli 8 vertici del Box (Bottom e Top)
	halfD := d * 0.5

	v000 := geometry.XYZ{X: -halfX, Y: -halfY, Z: -halfD}
	v100 := geometry.XYZ{X: halfX, Y: -halfY, Z: -halfD}
	v110 := geometry.XYZ{X: halfX, Y: halfY, Z: -halfD}
	v010 := geometry.XYZ{X: -halfX, Y: halfY, Z: -halfD}

	v001 := geometry.XYZ{X: -halfX, Y: -halfY, Z: halfD}
	v101 := geometry.XYZ{X: halfX, Y: -halfY, Z: halfD}
	v111 := geometry.XYZ{X: halfX, Y: halfY, Z: halfD}
	v011 := geometry.XYZ{X: -halfX, Y: halfY, Z: halfD}

	v.volume.ClearFaces()

	// Helper per aggiungere una faccia (2 triangoli)
	addQuad := func(vA, vB, vC, vD geometry.XYZ) {
		t0 := [3]geometry.XYZ{vA, vB, vC}
		t1 := [3]geometry.XYZ{vA, vC, vD}

		f0 := volumes.NewFace(t0, material)
		f1 := volumes.NewFace(t1, material)

		f0.SetUV(0.0, 0.0, 0.0, -1.0, 1.0, -1.0)
		f1.SetUV(0.0, 0.0, 1.0, -1.0, 1.0, 0.0)

		f0.LockUV(true)
		f1.LockUV(true)

		v.volume.AddFace(f0)
		v.volume.AddFace(f1)
	}

	// Front (Y = -halfY)
	addQuad(v001, v000, v100, v101)
	// Back (Y = halfY)
	addQuad(v111, v110, v010, v011)
	// Left (X = -halfW)
	addQuad(v011, v010, v000, v001)
	// Right (X = halfW)
	addQuad(v101, v100, v110, v111)
	// Top (Z = d)
	addQuad(v011, v001, v101, v111)
	// Bottom (Z = 0)
	addQuad(v000, v010, v110, v100)

	v.solver = v.volume.GetSolver()
	v.ent = v.solver.GetEntity()
	v.cfg = nil

	return v
}

// Setup initializes the sprite volume geometry, material, physics properties, UVs, and entity state.
func (v *Sprite) Setup(thing ithing.IThing) error {
	v.owner = thing
	vol := v.volume
	if err := vol.Setup(v.owner); err != nil {
		return err
	}
	v.solver = vol.GetSolver()
	v.ent = v.solver.GetEntity()
	vol.Rebuild()
	v.ent.LockUpright()
	return nil
}

// PartPrepare prepares the multi-element 3D object for part-based processing.
func (v *Sprite) PartPrepare() {
}

// PartFinalize invalidates the compiled state and recompiles the multi-element with the current tick.
func (v *Sprite) PartFinalize() {
}

// PartSetup is a no-op because Sprite does not expose detachable child parts.
func (v *Sprite) PartSetup(idx int, thing ithing.IThing) {
}

// IsMultiPart reports whether the sprite is composed of multiple parts; sprites are single-part.
func (v *Sprite) IsMultiPart() bool {
	return false
}

// GetSolver returns the collision solver associated with the vertices sprite.
func (v *Sprite) GetSolver() *collisions.Solver {
	return v.solver
}

// GetRigidFaces returns the rigid-body face set for the sprite, or nil when no rigid faces are available.
func (v *Sprite) GetRigidFaces() *volumes.Faces {
	return nil
}

// QueryOverlaps searches the sprite volume for objects whose AABB overlaps the given object's AABB.
func (v *Sprite) QueryOverlaps(object aabb.IObject, callback func(object aabb.IObject) bool) {
	v.volume.QueryOverlaps(object, callback)
}

// GetAABB returns the axis-aligned bounding box of the sprite's underlying entity.
func (v *Sprite) GetAABB() *aabb.AABB {
	if v.ent == nil {
		return nil
	}
	return v.ent.GetAABB()
}

// Compile updates the sprite's view volume from its current volume.
// It ignores tick and returns false because no geometry is rebuilt.
func (v *Sprite) Compile(tick uint64) bool {
	return false
}

// GetUIFaces returns the view volume faces for both face sets, zero offset, and the render mode.
func (v *Sprite) GetUIFaces() (*volumes.Faces, *volumes.Faces, float64, float64) {
	f := v.volume.GetFaces()
	return f, f, 0.0, vertices.RenderModeBillboard
}

// GetHash returns a deterministic state hash covering sprite faces, animated textures, and billboard mode.
func (v *Sprite) GetHash() uint64 {
	if v.volume == nil {
		return 0
	}
	fHash := v.volume.GetFaces().GetRenderHash()
	if fHash == 0 {
		return 0
	}
	h := geometry.MixU64(fHash, geometry.F32BitsStable(float32(vertices.RenderModeBillboard)))
	if h == 0 {
		return 1
	}
	return h
}

// HasParent reports whether the Sprite has a parent element.
func (v *Sprite) HasParent() bool {
	return false
}

// GetThing returns the owning thing associated with the Sprite, if any.
func (v *Sprite) GetThing() ithing.IThing {
	return v.owner
}

// PartLen returns the number of child parts exposed by this part.
func (v *Sprite) PartLen() int {
	return 0
}

// PartAt returns the child part at idx, or nil because a Part has no nested parts.
func (v *Sprite) PartAt(idx int) ithing.IThing {
	return nil
}

// PartVerticesAt returns the vertices for the part at the specified index.
func (v *Sprite) PartVerticesAt(idx int) ithing.IVertices {
	return nil
}

// PartImpact handles an impact applied to a part, but MultiSprite has no parts to affect.
func (v *Sprite) PartImpact(force, dirX, dirY, dirZ float64) {
	return
}

// PartBind is a no-op for a standalone segment because it has no child joints to bind.
func (v *Sprite) PartBind(jc *collisions.JointConstraint, canDetach bool, breakThreshold float64) {
}

// PartRelease is a no-op for a standalone segment because release is handled by its owning model.
func (v *Sprite) PartRelease() {
}

// PartSyncAttached is a no-op for a standalone segment with no child parts.
func (v *Sprite) PartSyncAttached() {
}

// IsPhysicsFree reports whether the Sprite is exempt from physics simulation.
func (v *Sprite) IsPhysicsFree() bool {
	return false
}

// SetAction applies the vertex action identified by idx.
func (v *Sprite) SetAction(idx int) {
	//TODO IMPLEMENT
	return
}

// SetRagdollMode switches the sprite to ragdoll physics mode.
func (v *Sprite) SetRagdollMode() {
}

// Deform applies an impulse-based deformation at impact within radius and reports whether the sprite changed.
func (v *Sprite) Deform(impact geometry.XYZ, impulse geometry.XYZ, radius float64) bool {
	return false
}

// DeformDent applies a dent centered at impact along normal with the given depth and radius.
// It reports whether the sprite geometry was changed.
func (v *Sprite) DeformDent(impact geometry.XYZ, normal geometry.XYZ, depth, radius float64) bool {
	return false
}

// IntersectRay tests a ray against the sprite and returns the hit distance, hit position, and whether it hit.
func (v *Sprite) IntersectRay(oX, oY, oZ, dirX, dirY, dirZ, maxDist float64) (float64, geometry.XYZ, bool) {
	return 0, geometry.XYZ{}, false
}
