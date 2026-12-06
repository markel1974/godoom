package vertices_multi_element_3d

import (
	"fmt"
	"math"
	"math/rand"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/model/ithing"
	"github.com/markel1974/godoom/mr_tech/model/materials"
	"github.com/markel1974/godoom/mr_tech/model/vertices/vertices_element_3d"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
)

// Elements manages per-part 3D entries, per-frame active volumes, and the living owner's Volume collider.
type Elements struct {
	entries    []*vertices_element_3d.Element3D
	ownerVol   *volumes.VolumeFixed
	volsA      []*volumes.Volume
	volsB      []*volumes.Volume
	lerpT      float64
	solver     *collisions.Solver
	emptyFaces *volumes.Faces
	faces      []*volumes.Face
}

// NewElements builds centered per-part entries and a real Volume + Solver for owner locomotion.
func NewElements(cfg *config.Thing, materials *materials.Materials, templates *vertices_element_3d.Templates) *Elements {
	tree := aabb.NewTree(uint32(volumes.TreeInitSize), 0.0)
	solver := collisions.NewSolver(true, cfg.Mass, cfg.Restitution, cfg.Friction, cfg.RestitutionCombine, cfg.FrictionCombine, cfg.GForce)
	ownerVol := volumes.NewVolumeFixed(0, cfg.Id+"_owner", "thing", tree, solver, false)

	emptyTree := aabb.NewTree(0, 0.0)
	v := &Elements{
		ownerVol:   ownerVol,
		solver:     ownerVol.GetSolver(),
		emptyFaces: volumes.NewFaces(emptyTree, int(emptyTree.Capacity()), false),
	}

	numParts := len(cfg.MultiElement3D.Parts)
	if numParts == 0 {
		panic(fmt.Sprintf("no parts found in vertices_3d"))
	}
	v.entries = make([]*vertices_element_3d.Element3D, numParts)
	v.volsA = make([]*volumes.Volume, numParts)
	v.volsB = make([]*volumes.Volume, numParts)

	salt := uint64(rand.Intn(512))
	restitution := cfg.Restitution
	friction := math.Max(cfg.Friction, 0.55)
	gForce := cfg.GForce

	for i, part := range cfg.MultiElement3D.Parts {
		if part == nil {
			panic(fmt.Sprintf("nil part found in vertices_3d"))
		}
		c := cfg.Clone()
		c.Element3D = part
		c.MultiElement3D = nil
		entry := vertices_element_3d.NewElement3D(c, materials, templates)
		entry.SetSalt(salt)
		partMass := cfg.Mass / float64(numParts)
		if cfg.Mass > 0 && partMass < 1.0 {
			partMass = 1.0
		}
		entry.CenterFrames(partMass, restitution, friction, gForce)
		v.entries[i] = entry
		if entry.GetVolumesLen() == 0 || entry.GetVolume(0) == nil {
			panic(fmt.Sprintf("empty volumes found in vertices_3d"))
		}
	}

	return v
}

// Setup binds the owner locomotion Volume solver to thing.
func (v *Elements) Setup(thing ithing.IThing) error {
	return v.ownerVol.Setup(thing)
}

// QueryOverlaps queries face overlaps against the owner's local-space bounding Volume.
func (v *Elements) QueryOverlaps(object aabb.IObject, callback func(object aabb.IObject) bool) {
	v.ownerVol.QueryOverlaps(object, callback)
}

// Bind advances animation frames for entry i at tick and caches its active volumes and lerpT.
func (v *Elements) Bind(i int, tick uint64) {
	element := v.entries[i]
	element.AdvanceAnimation(tick)
	volA, volB, lerpT := element.GetVolumes()
	if i == 0 {
		v.lerpT = lerpT
	}
	v.volsA[i] = volA
	v.volsB[i] = volB
}

// Len returns the number of 3D vertex elements.
func (v *Elements) Len() int {
	return len(v.entries)
}

// GetSolver returns the collision solver associated with the owner locomotion Volume.
func (v *Elements) GetSolver() *collisions.Solver {
	return v.solver
}

// GetEntry returns the vertices entry at index i, or nil if i is out of range.
func (v *Elements) GetEntry(i int) *vertices_element_3d.Element3D {
	if i >= 0 && i < len(v.entries) {
		return v.entries[i]
	}
	return nil
}

// UpdateEntityBounds rebuilds the owner locomotion box Volume and entity dimensions from compiled model bounds.
func (v *Elements) UpdateEntityBounds(minX, minY, minZ, maxX, maxY, maxZ float64) {
	v.ownerVol.UpdateEntityBounds(minX, minY, minZ, maxX, maxY, maxZ)
}
