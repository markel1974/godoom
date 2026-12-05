package vertices_multi_element_3d

import (
	"fmt"
	"math"
	"math/rand"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/ithing"
	"github.com/markel1974/godoom/mr_tech/model/materials"
	"github.com/markel1974/godoom/mr_tech/model/vertices/vertices_element_3d"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

// Elements manages per-part 3D entries, per-frame active volumes, and the living owner's Volume collider.
type Elements struct {
	entries    []*vertices_element_3d.Element3D
	ownerVol   *volumes.Volume
	volsA      []*volumes.Volume
	volsB      []*volumes.Volume
	lerpT      float64
	ent        *rigid_body.Entity
	emptyFaces *volumes.Faces
	faces      []*volumes.Face
}

// NewElements builds centered per-part entries and a real Volume + Solver for owner locomotion.
func NewElements(cfg *config.Thing, materials *materials.Materials, templates *vertices_element_3d.Templates) *Elements {
	ownerVol := volumes.NewVolumeDynamic(0, cfg.Id+"_owner", "thing", cfg.Mass, cfg.Restitution, cfg.Friction, cfg.RestitutionCombine, cfg.FrictionCombine, cfg.GForce)
	v := &Elements{
		ownerVol:   ownerVol,
		ent:        ownerVol.GetSolver().GetEntity(),
		emptyFaces: volumes.NewFaces(aabb.NewTree(0, 0.0), false),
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
	return v.ownerVol.GetSolver()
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
	if minX > maxX {
		return
	}

	if len(v.faces) == 0 {
		v000 := geometry.XYZ{X: minX, Y: minY, Z: minZ}
		v100 := geometry.XYZ{X: maxX, Y: minY, Z: minZ}
		v110 := geometry.XYZ{X: maxX, Y: maxY, Z: minZ}
		v010 := geometry.XYZ{X: minX, Y: maxY, Z: minZ}
		v001 := geometry.XYZ{X: minX, Y: minY, Z: maxZ}
		v101 := geometry.XYZ{X: maxX, Y: minY, Z: maxZ}
		v111 := geometry.XYZ{X: maxX, Y: maxY, Z: maxZ}
		v011 := geometry.XYZ{X: minX, Y: maxY, Z: maxZ}
		v.faces = append(v.faces, volumes.NewFace([3]geometry.XYZ{v000, v010, v110}, nil))
		v.faces = append(v.faces, volumes.NewFace([3]geometry.XYZ{v000, v110, v100}, nil))
		//addQuad(v001, v101, v111, v011) // top
		v.faces = append(v.faces, volumes.NewFace([3]geometry.XYZ{v001, v101, v111}, nil))
		v.faces = append(v.faces, volumes.NewFace([3]geometry.XYZ{v001, v111, v011}, nil))
		//addQuad(v000, v100, v101, v001) // front
		v.faces = append(v.faces, volumes.NewFace([3]geometry.XYZ{v000, v100, v101}, nil))
		v.faces = append(v.faces, volumes.NewFace([3]geometry.XYZ{v000, v101, v001}, nil))
		//addQuad(v010, v011, v111, v110) // back
		v.faces = append(v.faces, volumes.NewFace([3]geometry.XYZ{v010, v011, v111}, nil))
		v.faces = append(v.faces, volumes.NewFace([3]geometry.XYZ{v010, v111, v110}, nil))
		//addQuad(v000, v001, v011, v010) // left
		v.faces = append(v.faces, volumes.NewFace([3]geometry.XYZ{v000, v001, v011}, nil))
		v.faces = append(v.faces, volumes.NewFace([3]geometry.XYZ{v000, v011, v010}, nil))
		//addQuad(v100, v110, v111, v101) // right
		v.faces = append(v.faces, volumes.NewFace([3]geometry.XYZ{v100, v110, v111}, nil))
		v.faces = append(v.faces, volumes.NewFace([3]geometry.XYZ{v100, v111, v101}, nil))
		for _, f := range v.faces {
			v.ownerVol.AddFace(f)
		}
		v.ownerVol.Rebuild()
		return
	}

	v000 := geometry.XYZ32{X: float32(minX), Y: float32(minY), Z: float32(minZ)}
	v100 := geometry.XYZ32{X: float32(maxX), Y: float32(minY), Z: float32(minZ)}
	v110 := geometry.XYZ32{X: float32(maxX), Y: float32(maxY), Z: float32(minZ)}
	v010 := geometry.XYZ32{X: float32(minX), Y: float32(maxY), Z: float32(minZ)}
	v001 := geometry.XYZ32{X: float32(minX), Y: float32(minY), Z: float32(maxZ)}
	v101 := geometry.XYZ32{X: float32(maxX), Y: float32(minY), Z: float32(maxZ)}
	v111 := geometry.XYZ32{X: float32(maxX), Y: float32(maxY), Z: float32(maxZ)}
	v011 := geometry.XYZ32{X: float32(minX), Y: float32(maxY), Z: float32(maxZ)}
	v.faces[0].SetTri(v000, v010, v110)
	v.faces[1].SetTri(v000, v110, v100)
	//addQuad(v001, v101, v111, v011) // top
	v.faces[2].SetTri(v001, v101, v111)
	v.faces[3].SetTri(v001, v111, v011)
	//addQuad(v000, v100, v101, v001) // front
	v.faces[4].SetTri(v000, v100, v101)
	v.faces[5].SetTri(v000, v101, v001)
	//addQuad(v010, v011, v111, v110) // back
	v.faces[6].SetTri(v010, v011, v111)
	v.faces[7].SetTri(v010, v111, v110)
	//addQuad(v000, v001, v011, v010) // left
	v.faces[8].SetTri(v000, v001, v011)
	v.faces[9].SetTri(v000, v011, v010)
	//addQuad(v100, v110, v111, v101) // right
	v.faces[10].SetTri(v100, v110, v111)
	v.faces[11].SetTri(v100, v111, v101)
	v.ownerVol.Rebuild()
	//v.ent.SetSize(maxX-minX, maxY-minY, maxZ-minZ)
}
