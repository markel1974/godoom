package volumes

import (
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
)

// VolumeFixed represents a fixed volume wrapper for spatial geometry and physics state.
type VolumeFixed struct {
	vol *Volume
}

// NewVolumeFixed creates a fixed volume wrapper with the given identifiers and physics settings.
func NewVolumeFixed(modelId int, id string, tag string, mass, restitution, friction float64, restCombine, frictionCombine int, gForce float64) *VolumeFixed {
	return &VolumeFixed{
		vol: NewVolumeDynamic(modelId, id, tag, mass, restitution, friction, restCombine, frictionCombine, gForce),
	}
}

// Setup initializes the underlying volume with the given object and returns any setup error.
func (v *VolumeFixed) Setup(object aabb.IObject) error {
	return v.vol.Setup(object)
}

// GetSolver returns the collision solver used by this fixed volume.
func (v *VolumeFixed) GetSolver() *collisions.Solver {
	return v.vol.GetSolver()
}

// QueryOverlaps calls callback for each object whose AABB overlaps the given object's AABB.
func (v *VolumeFixed) QueryOverlaps(object aabb.IObject, callback func(object aabb.IObject) bool) {
	v.vol.QueryOverlaps(object, callback)
}

// UpdateEntityBounds sets the fixed volume to the axis-aligned bounds defined by the given minimum and maximum corners.
// It initializes the box geometry when empty and rebuilds the volume after changes.
func (v *VolumeFixed) UpdateEntityBounds(minX, minY, minZ, maxX, maxY, maxZ float64) {
	if minX > maxX {
		return
	}
	if v.vol.GetFaceCount() == 0 {
		v000 := geometry.XYZ{X: minX, Y: minY, Z: minZ}
		v100 := geometry.XYZ{X: maxX, Y: minY, Z: minZ}
		v110 := geometry.XYZ{X: maxX, Y: maxY, Z: minZ}
		v010 := geometry.XYZ{X: minX, Y: maxY, Z: minZ}
		v001 := geometry.XYZ{X: minX, Y: minY, Z: maxZ}
		v101 := geometry.XYZ{X: maxX, Y: minY, Z: maxZ}
		v111 := geometry.XYZ{X: maxX, Y: maxY, Z: maxZ}
		v011 := geometry.XYZ{X: minX, Y: maxY, Z: maxZ}
		// bottom
		v.vol.AddFace(NewFace([3]geometry.XYZ{v000, v010, v110}, nil))
		v.vol.AddFace(NewFace([3]geometry.XYZ{v000, v110, v100}, nil))
		// top
		v.vol.AddFace(NewFace([3]geometry.XYZ{v001, v101, v111}, nil))
		v.vol.AddFace(NewFace([3]geometry.XYZ{v001, v111, v011}, nil))
		// front
		v.vol.AddFace(NewFace([3]geometry.XYZ{v000, v100, v101}, nil))
		v.vol.AddFace(NewFace([3]geometry.XYZ{v000, v101, v001}, nil))
		// back
		v.vol.AddFace(NewFace([3]geometry.XYZ{v010, v011, v111}, nil))
		v.vol.AddFace(NewFace([3]geometry.XYZ{v010, v111, v110}, nil))
		// left
		v.vol.AddFace(NewFace([3]geometry.XYZ{v000, v001, v011}, nil))
		v.vol.AddFace(NewFace([3]geometry.XYZ{v000, v011, v010}, nil))
		// right
		v.vol.AddFace(NewFace([3]geometry.XYZ{v100, v110, v111}, nil))
		v.vol.AddFace(NewFace([3]geometry.XYZ{v100, v111, v101}, nil))

		v.vol.Rebuild()
		return
	}

	x0, y0, z0 := float32(minX), float32(minY), float32(minZ)
	x1, y1, z1 := float32(maxX), float32(maxY), float32(maxZ)

	// bottom
	v.vol.GetFace(0).SetTri(x0, y0, z0, x0, y1, z0, x1, y1, z0)
	v.vol.GetFace(1).SetTri(x0, y0, z0, x1, y1, z0, x1, y0, z0)
	// top
	v.vol.GetFace(2).SetTri(x0, y0, z1, x1, y0, z1, x1, y1, z1)
	v.vol.GetFace(3).SetTri(x0, y0, z1, x1, y1, z1, x0, y1, z1)
	// front
	v.vol.GetFace(4).SetTri(x0, y0, z0, x1, y0, z0, x1, y0, z1)
	v.vol.GetFace(5).SetTri(x0, y0, z0, x1, y0, z1, x0, y0, z1)
	// back
	v.vol.GetFace(6).SetTri(x0, y1, z0, x0, y1, z1, x1, y1, z1)
	v.vol.GetFace(7).SetTri(x0, y1, z0, x1, y1, z1, x1, y1, z0)
	// left
	v.vol.GetFace(8).SetTri(x0, y0, z0, x0, y0, z1, x0, y1, z1)
	v.vol.GetFace(9).SetTri(x0, y0, z0, x0, y1, z1, x0, y1, z0)
	// right
	v.vol.GetFace(10).SetTri(x1, y0, z0, x1, y1, z0, x1, y1, z1)
	v.vol.GetFace(11).SetTri(x1, y0, z0, x1, y1, z1, x1, y0, z1)
	v.vol.Rebuild()
}
