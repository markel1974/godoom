package volumes

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/geometry"
)

// Defines deformation subdivision limits and edge thresholds used to constrain generated geometry.
const (
	deformMaxSubdivisionPasses = 12
	deformMaxFaces             = 65536
	deformMinEdge              = 1.0
	minEdgeSq                  = (deformMinEdge * 2.0) * (deformMinEdge * 2.0)
)

// VertexKey identifies a 3D vertex by the bit patterns of its single-precision coordinates.
type VertexKey struct {
	x, y, z uint32
}

// MakeVertexKey returns a stable key for p using its float32 component bit patterns.
// It normalizes zero components so -0 and +0 produce the same key.
func MakeVertexKey(p geometry.XYZ32) VertexKey {
	if p.X == 0 {
		p.X = 0
	}
	if p.Y == 0 {
		p.Y = 0
	}
	if p.Z == 0 {
		p.Z = 0
	}

	return VertexKey{
		x: math.Float32bits(p.X),
		y: math.Float32bits(p.Y),
		z: math.Float32bits(p.Z),
	}
}

// EdgeKey identifies an undirected edge by a canonical pair of vertex keys.
type EdgeKey struct {
	a, b VertexKey
}

// MakeEdgeKey returns an order-independent key for the edge connecting a and b.
func MakeEdgeKey(a, b geometry.XYZ32) EdgeKey {
	lessVertex := func(a, b VertexKey) bool {
		if a.x != b.x {
			return a.x < b.x
		}
		if a.y != b.y {
			return a.y < b.y
		}
		return a.z < b.z
	}
	ka, kb := MakeVertexKey(a), MakeVertexKey(b)
	if lessVertex(kb, ka) {
		ka, kb = kb, ka
	}
	return EdgeKey{a: ka, b: kb}
}

// SmoothVertKey identifies a vertex position rounded to fixed precision for smoothing adjacency lookup.
type SmoothVertKey struct {
	x, y, z int64
}

// MakeSmoothVertKey returns a SmoothVertKey by rounding each coordinate to a 0.01-unit grid.
func MakeSmoothVertKey(p geometry.XYZ32) SmoothVertKey {
	return SmoothVertKey{
		x: int64(math.Round(float64(p.X) * 100.0)),
		y: int64(math.Round(float64(p.Y) * 100.0)),
		z: int64(math.Round(float64(p.Z) * 100.0)),
	}
}
