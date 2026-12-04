package vertices_multi_sprite

import (
	"fmt"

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

// MultiSprite represents a renderable entity composed from multiple sprites with physics and collision integration.
type MultiSprite struct {
	solver        *collisions.Solver
	owner         ithing.IThing
	ent           *rigid_body.Entity
	cfg           *config.Thing
	materials     *materials.Materials
	volumes       []*volumes.Volume
	comp          *Composer
	renderMode    float64
	debug         bool
	clampAnim     []bool
	standingHalfH float64
	minX          float64
	minY          float64
	minZ          float64
	maxX          float64
	maxY          float64
	maxZ          float64
	treeVol       *volumes.Volume
	treeRebuilds  uint64
	//currentAngle  int
}

// NewMultiSprite creates a MultiSprite from the given thing configuration and material registry.
// It initializes view volumes, shared collision structures, rendering mode, animation clamps, and physics state.
func NewMultiSprite(cfg *config.Thing, materials *materials.Materials) *MultiSprite {
	v := &MultiSprite{
		cfg:       cfg,
		materials: materials,
		solver:    nil,
		volumes:   make([]*volumes.Volume, len(cfg.MultiSprite.Views)),
		//currentAngle:  0,
		renderMode: vertices.RenderModeBillboard,
		clampAnim:  make([]bool, len(cfg.MultiSprite.Views)),
		debug:      false,
	}

	v.standingHalfH = 0
	if len(v.cfg.MultiSprite.Views) > 0 {
		if mat0 := v.materials.GetMaterial(v.cfg.MultiSprite.Views[0]); mat0 != nil {
			if head0 := mat0.GetHeadFrame(); head0 != nil {
				_, h0 := head0.GetSize()
				v.standingHalfH = h0 * 0.5
			}
		}
	}
	if v.standingHalfH <= 0 {
		v.standingHalfH = v.cfg.Height * 0.5
	}
	if v.standingHalfH <= 0 {
		v.standingHalfH = 28.0
	}
	if v.debug {
		v.renderMode = vertices.RenderModeModel3D
	}
	// Pre-size a single shared AABB tree for 14-face views (2 visual + 12 box = 27 nodes < 32) so switches allocate zero nodes.
	const multiSpriteInitTreeNodes = 32
	sharedTree := aabb.NewTree(multiSpriteInitTreeNodes, 0.0)
	sharedSolver := collisions.NewSolver(true, v.cfg.Mass, v.cfg.Restitution, v.cfg.Friction, v.cfg.RestitutionCombine, v.cfg.FrictionCombine, v.cfg.GForce)
	for viewIdx, view := range v.cfg.MultiSprite.Views {
		if view == nil {
			panic(fmt.Sprintf("view is nil for viewIdx %d", viewIdx))
		}
		if len(view.Textures) == 0 {
			panic(fmt.Sprintf("view Frames is empty for viewIdx %d", viewIdx))
		}
		baseId := fmt.Sprintf("%s_multisprite_anim_%d", v.cfg.Id, viewIdx)
		thingId := fmt.Sprintf("thing_%s_%d", v.cfg.Id, viewIdx)
		volume := volumes.NewVolumeDynamicShared(viewIdx, baseId, thingId, sharedTree, sharedSolver)
		mat := v.materials.GetMaterial(view)
		faces, err := v.createFaces(mat)
		if err != nil {
			panic(fmt.Sprintf("[error] NewVerticesMultiSprite createFaces error: %s", err.Error()))
		}
		for _, face := range faces {
			volume.AddFace(face)
		}
		volume.RebuildGeometry()
		v.volumes[viewIdx] = volume
	}

	v.comp = NewComposer(v.volumes[0])
	v.solver = v.comp.GetSolver()
	v.ent = v.solver.GetEntity()
	v.ensureActiveTree()

	for _, viewIdx := range v.cfg.MultiSprite.Clamps {
		if viewIdx < len(v.volumes) {
			v.clampAnim[viewIdx] = true
		}
	}
	v.cfg = nil

	return v
}

// Setup initializes the multi-sprite owner, composer, solver, entity, and bounds.
func (v *MultiSprite) Setup(thing ithing.IThing) error {
	v.owner = thing
	for _, volume := range v.volumes {
		//volume.SetThing(thing)
		if v.renderMode == vertices.RenderModeBillboard {
			volume.GetSolver().GetEntity().LockUpright()
		}
	}

	if err := v.comp.Setup(v.owner); err != nil {
		return err
	}
	v.solver = v.comp.GetSolver()
	v.ent = v.solver.GetEntity()
	v.Compile(0)
	return nil
}

// PartPrepare prepares the multi-element 3D object for part-based processing.
func (v *MultiSprite) PartPrepare() {
}

// PartFinalize invalidates the compiled state and recompiles the multi-element with the current tick.
func (v *MultiSprite) PartFinalize() {
}

// PartSetup accepts part lifecycle callbacks; MultiSprite has no detachable parts to initialize.
func (v *MultiSprite) PartSetup(idx int, thing ithing.IThing) {
}

// IsMultiPart reports whether the sprite is composed of multiple attached parts.
func (v *MultiSprite) IsMultiPart() bool {
	return false
}

// GetSolver returns the collision solver shared by the MultiSprite and its volumes.
func (v *MultiSprite) GetSolver() *collisions.Solver {
	return v.solver
}

// GetRigidFaces returns the rigid-body collision faces, or nil when none are available.
func (v *MultiSprite) GetRigidFaces() *volumes.Faces {
	return nil
}

// HasParent reports whether this multi-sprite is attached to a parent thing.
func (v *MultiSprite) HasParent() bool {
	return false
}

// GetThing returns the owner thing associated with the MultiSprite.
func (v *MultiSprite) GetThing() ithing.IThing {
	return v.owner
}

// PartLen returns the number of parts attached to this sprite.
func (v *MultiSprite) PartLen() int {
	return 0
}

// PartAt returns the multipart child at idx, or nil if no such part exists.
func (v *MultiSprite) PartAt(idx int) ithing.IThing {
	return nil
}

// PartVerticesAt returns the vertices for the part at the specified index.
func (v *MultiSprite) PartVerticesAt(idx int) ithing.IVertices {
	return nil
}

// PartBind is a no-op for a standalone segment because it has no child joints to bind.
func (v *MultiSprite) PartBind(jc *collisions.JointConstraint, canDetach bool, breakThreshold float64) {
}

// PartRelease is a no-op for a standalone segment because release is handled by its owning model.
func (v *MultiSprite) PartRelease() {
}

// PartSyncAttached synchronizes attached parts with the current sprite state.
func (v *MultiSprite) PartSyncAttached() {
}

// IsPhysicsFree reports whether the multi-sprite is exempt from physics simulation.
func (v *MultiSprite) IsPhysicsFree() bool {
	return false
}

// updateBounds recalculates local bounding extents from the entity size and standing height offset.
func (v *MultiSprite) updateBounds() {
	ent := v.ent
	width, _, height := ent.GetSize()
	halfW := width * 0.5
	v.minX = -halfW
	v.maxX = halfW
	v.minY = -halfW
	v.maxY = halfW
	v.minZ = -v.standingHalfH
	v.maxZ = -v.standingHalfH + height
}

// QueryOverlaps checks for overlaps between the active volume and object, invoking callback for each match.
func (v *MultiSprite) QueryOverlaps(object aabb.IObject, callback func(object aabb.IObject) bool) {
	v.comp.QueryOverlaps(object, callback)
}

// GetAABB returns the bounding box of the underlying entity, or nil if no entity is set.
func (v *MultiSprite) GetAABB() *aabb.AABB {
	if v.ent == nil {
		return nil
	}
	return v.ent.GetAABB()
}

// ensureActiveTree rebuilds and records the active volume tree when it changes.
func (v *MultiSprite) ensureActiveTree() {
	if v.comp == nil {
		return
	}
	activeVol := v.comp.GetVolume()
	if activeVol == nil || v.treeVol == activeVol {
		return
	}
	activeVol.RebuildTree()
	v.treeVol = activeVol
	v.treeRebuilds++
}

// Compile refreshes the active volume tree and rebuilds the entity AABB from the current sprite bounds.
func (v *MultiSprite) Compile(tick uint64) bool {
	v.ensureActiveTree()
	ent := v.ent
	v.updateBounds()
	cx, cy, cz := ent.GetCenter()
	ent.GetAABB().Rebuild(cx+v.minX, cy+v.minY, cz+v.minZ, cx+v.maxX, cy+v.maxY, cz+v.maxZ)
	return true
}

// GetUIFaces returns the current UI face set for rendering, with no offset and the configured render mode.
func (v *MultiSprite) GetUIFaces() (*volumes.Faces, *volumes.Faces, float64, float64) {
	f := v.comp.GetFaces()
	return f, f, 0.0, v.renderMode
}

// GetHash returns a nonzero render hash for the current faces and render mode, or 0 when unavailable.
func (v *MultiSprite) GetHash() uint64 {
	if v.comp == nil {
		return 0
	}
	fHash := v.comp.GetFaces().GetRenderHash()
	if fHash == 0 {
		return 0
	}
	h := geometry.MixU64(fHash, geometry.F32BitsStable(float32(v.renderMode)))
	if h == 0 {
		return 1
	}
	return h
}

// SetAction switches to the action volume at idx and restarts face animations when the action is valid.
func (v *MultiSprite) SetAction(idx int) {
	if idx < 0 {
		return
	}
	if !v.computeAction(idx, 0) {
		return
	}

	// Restart animation for all faces in the new action volume
	if faces := v.comp.GetFaces(); faces != nil {
		faces.BumpVersion()
		for i := 0; i < faces.Len(); i++ {
			f := faces.At(i)
			if f == nil {
				continue
			}
			if mat := f.GetMaterial(); mat != nil {
				mat.RestartAnim()
				if v.clampAnim[idx] {
					mat.SetClampAnim(true)
				}
			}
		}
	}
}

// SetRagdollMode is a no-op for MultiSprite instances.
func (v *MultiSprite) SetRagdollMode() {
}

// computeAction selects the volume for action, falling back to action 0 when out of range.
// It updates the composer volume, active tree, and bounds, then reports success.
func (v *MultiSprite) computeAction(action int, angle int) bool {
	if action < 0 || action >= len(v.volumes) {
		action = 0
	}
	activeVolume := v.volumes[action]
	//activeVolume := v.volumes[v.currentAngle]
	v.comp.SetVolume(activeVolume)
	v.ensureActiveTree()
	v.updateBounds()
	return true
}

// createFaces builds render and collision faces for the sprite using the material's head frame dimensions.
// createFaces returns an error when the material or its texture is nil.
func (v *MultiSprite) createFaces(material *textures.Material) ([]*volumes.Face, error) {
	if material == nil {
		return nil, fmt.Errorf("material is nil")
	}
	tex := material.GetHeadFrame()
	if tex == nil {
		return nil, fmt.Errorf("texture is nil")
	}
	material.SetCullMode(config.CullNone)
	width, height := tex.GetSize()
	halfW := width * 0.5
	halfY := halfW
	zMin := -v.standingHalfH
	zMax := -v.standingHalfH + height

	var faces []*volumes.Face

	// PIANO VISIVO (Render) Posizionato ESATTAMENTE ancorato a zMin/zMax con il materiale visibile.
	// TL BL BR
	t0 := [3]geometry.XYZ{{X: -halfW, Y: 0.0, Z: zMax}, {X: -halfW, Y: 0.0, Z: zMin}, {X: halfW, Y: 0.0, Z: zMin}}
	f0 := volumes.NewFace(t0, material)
	f0.SetUV(0.0, 0.0, 0.0, -1.0, 1.0, -1.0)
	f0.LockUV(true)
	faces = append(faces, f0)
	// TL BR TR
	t1 := [3]geometry.XYZ{{X: -halfW, Y: 0.0, Z: zMax}, {X: halfW, Y: 0.0, Z: zMin}, {X: halfW, Y: 0.0, Z: zMax}}
	f1 := volumes.NewFace(t1, material)
	f1.SetUV(0.0, 0.0, 1.0, -1.0, 1.0, 0.0)
	f1.LockUV(true)
	faces = append(faces, f1)

	addPhysicsQuad := func(vA, vB, vC, vD geometry.XYZ, tag string, mat *textures.Material) {
		f0Phys := volumes.NewFace([3]geometry.XYZ{vA, vB, vC}, mat) // NIL MATERIAL
		f1Phys := volumes.NewFace([3]geometry.XYZ{vA, vC, vD}, mat) // NIL MATERIAL
		faces = append(faces, f0Phys, f1Phys)
	}

	var debug *textures.Material = nil
	if v.debug {
		debug = material
	}

	v000 := geometry.XYZ{X: -halfW, Y: -halfY, Z: zMin}
	v100 := geometry.XYZ{X: halfW, Y: -halfY, Z: zMin}
	v110 := geometry.XYZ{X: halfW, Y: halfY, Z: zMin}
	v010 := geometry.XYZ{X: -halfW, Y: halfY, Z: zMin}

	v001 := geometry.XYZ{X: -halfW, Y: -halfY, Z: zMax}
	v101 := geometry.XYZ{X: halfW, Y: -halfY, Z: zMax}
	v111 := geometry.XYZ{X: halfW, Y: halfY, Z: zMax}
	v011 := geometry.XYZ{X: -halfW, Y: halfY, Z: zMax}

	addPhysicsQuad(v001, v000, v100, v101, "Front", debug)  // Front
	addPhysicsQuad(v111, v110, v010, v011, "Back", debug)   // Back
	addPhysicsQuad(v011, v010, v000, v001, "Left", debug)   // Left
	addPhysicsQuad(v101, v100, v110, v111, "Right", debug)  // Right
	addPhysicsQuad(v011, v001, v101, v111, "Top", debug)    // Top
	addPhysicsQuad(v000, v010, v110, v100, "Bottom", debug) // Bottom

	return faces, nil
}

// Deform applies an impulse-based deformation at impact within radius and reports whether the sprite changed.
func (v *MultiSprite) Deform(impact geometry.XYZ, impulse geometry.XYZ, radius float64) bool {
	return false
}

// DeformDent applies a localized dent at impact along normal, with the given depth and radius.
// DeformDent reports whether the sprite geometry was changed.
func (v *MultiSprite) DeformDent(impact geometry.XYZ, normal geometry.XYZ, depth, radius float64) bool {
	return false
}

// IntersectRay tests a ray against the active sprite volume up to maxDist.
// It returns the hit distance, hit position, and whether an intersection was found.
func (v *MultiSprite) IntersectRay(oX, oY, oZ, dirX, dirY, dirZ, maxDist float64) (float64, geometry.XYZ, bool) {
	return 0, geometry.XYZ{}, false
}

// PartImpact handles an impact applied to a part, but MultiSprite has no parts to affect.
func (v *MultiSprite) PartImpact(force, dirX, dirY, dirZ float64) {
	return
}
