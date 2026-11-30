package aabb

import (
	"math"
)

type OnChangeT func(a *AABB)

var _onChange = func(a *AABB) {

}

// IObject represents an interface defining objects that can provide an Axes-Aligned Bounding Box (AABB).
// GetAABB retrieves the AABB associated with the object implementing the IAABB interface.
type IObject interface {
	GetAABB() *AABB
}

// slabAxis computes the clipped ray [tNear, tFar] interval along a single axis,
// avoiding 0*Inf NaNs when the ray runs parallel to and lies on a slab boundary.
func slabAxis(o, minB, maxB, invDir float64) (float64, float64) {
	if math.IsInf(invDir, 0) {
		if !(o >= minB && o <= maxB) {
			return math.Inf(1), math.Inf(-1)
		}
		return math.Inf(-1), math.Inf(1)
	}
	t1 := (minB - o) * invDir
	t2 := (maxB - o) * invDir
	return min(t1, t2), max(t1, t2)
}

// intersectFrustumBounds reports whether the axis-aligned bounds intersect the frustum.
// It returns false for nil or uninitialized frustums and may use cached bounds for early rejection.
func intersectFrustumBounds(minX, minY, minZ, maxX, maxY, maxZ float64, f *Frustum) bool {
	if f == nil || f.Planes[0] == nil {
		return false
	}
	if f.hasBounds && (maxX < f.bMinX || minX > f.bMaxX || maxY < f.bMinY || minY > f.bMaxY || maxZ < f.bMinZ || minZ > f.bMaxZ) {
		return false
	}
	for i := range 6 {
		p := f.Planes[i]
		pX := minX
		if p.NormalX > 0 {
			pX = maxX
		}
		pY := minY
		if p.NormalY > 0 {
			pY = maxY
		}
		pZ := minZ
		if p.NormalZ > 0 {
			pZ = maxZ
		}
		if p.NormalX*pX+p.NormalY*pY+p.NormalZ*pZ+p.D < 0 {
			return false
		}
	}
	return true
}

// AABB represents an axis-aligned bounding box in 3D space, defined by its minimum and maximum coordinates.
type AABB struct {
	index    int64
	minX     float64
	minY     float64
	minZ     float64
	maxX     float64
	maxY     float64
	maxZ     float64
	onChange OnChangeT
}

// MakeAABB initializes an AABB value with default uninitialized bounds.
func MakeAABB() AABB {
	return AABB{
		index:    -1,
		onChange: _onChange,
	}
}

// NewAABB creates and returns a new axis-aligned bounding box (AABB) with default uninitialized properties.
func NewAABB() *AABB {
	a := MakeAABB()
	return &a
}

// SetOnChange registers a callback function invoked whenever the AABB boundaries change.
func (a *AABB) SetOnChange(fn OnChangeT) {
	if fn == nil {
		a.onChange = _onChange
		return
	}
	a.onChange = fn
}

// Rebuild recalculates and sets the bounds of the AABB using the specified minimum and maximum coordinates.
func (a *AABB) Rebuild(minX float64, minY float64, minZ float64, maxX float64, maxY float64, maxZ float64) {
	//if a.minX == minX && a.minY == minY && a.minZ == minZ && a.maxX == maxX && a.maxY == maxY && a.maxZ == maxZ {
	//	return
	//}
	if diff := (math.Float64bits(a.minX) ^ math.Float64bits(minX)) |
		(math.Float64bits(a.minY) ^ math.Float64bits(minY)) |
		(math.Float64bits(a.minZ) ^ math.Float64bits(minZ)) |
		(math.Float64bits(a.maxX) ^ math.Float64bits(maxX)) |
		(math.Float64bits(a.maxY) ^ math.Float64bits(maxY)) |
		(math.Float64bits(a.maxZ) ^ math.Float64bits(maxZ)); diff == 0 {
		return
	}
	a.minX = minX
	a.minY = minY
	a.minZ = minZ
	a.maxX = maxX
	a.maxY = maxY
	a.maxZ = maxZ

	if a.onChange != nil {
		a.onChange(a)
	}
}

// Translate shifts the AABB by the specified displacement.
func (a *AABB) Translate(dx, dy, dz float64) {
	if dx == 0.0 && dy == 0.0 && dz == 0.0 {
		return
	}
	a.minX += dx
	a.maxX += dx
	a.minY += dy
	a.maxY += dy
	a.minZ += dz
	a.maxZ += dz

	if a.onChange != nil {
		a.onChange(a)
	}
}

// GetMinMax returns the minimum and maximum coordinates (minX, minY, minZ, maxX, maxY, maxZ) of the AABB.
func (a *AABB) GetMinMax() (float64, float64, float64, float64, float64, float64) {
	return a.minX, a.minY, a.minZ, a.maxX, a.maxY, a.maxZ
}

// GetBounds returns the minimum and maximum coordinates (minX, minY, minZ, maxX, maxY, maxZ) of the AABB.
func (a *AABB) GetBounds() (float64, float64, float64, float64, float64, float64) {
	return a.minX, a.minY, a.minZ, a.maxX, a.maxY, a.maxZ
}

// GetIndex returns the current index value of the AABB instance as an int64.
func (a *AABB) GetIndex() int64 {
	return a.index
}

// SetIndex sets the index of the AABB to the specified value.
func (a *AABB) SetIndex(index int64) {
	a.index = index
}

// GetWidth calculates and returns the width of the AABB by subtracting minX from maxX.
func (a *AABB) GetWidth() float64 {
	return a.maxX - a.minX
}

// GetHeight calculates and returns the height of the AABB by subtracting minY from maxY.
func (a *AABB) GetHeight() float64 {
	return a.maxY - a.minY
}

// GetMinY returns the minimum Y-coordinate (minY) of the AABB.
func (a *AABB) GetMinY() float64 {
	return a.minY
}

// GetMaxY returns the maximum Y-coordinate value (maxY) of the AABB instance.
func (a *AABB) GetMaxY() float64 {
	return a.maxY
}

// GetMinX returns the minimum X coordinate of the AABB.
func (a *AABB) GetMinX() float64 {
	return a.minX
}

// GetMaxX returns the maximum x-coordinate (maxX) of the AABB.
func (a *AABB) GetMaxX() float64 {
	return a.maxX
}

// GetMinZ returns the minimum Z-coordinate of the AABB.
func (a *AABB) GetMinZ() float64 {
	return a.minZ
}

// GetMaxZ returns the maximum Z-coordinate of the axis-aligned bounding box.
func (a *AABB) GetMaxZ() float64 {
	return a.maxZ
}

// GetDepth calculates and returns the depth of the AABB as the difference between maxZ and minZ.
func (a *AABB) GetDepth() float64 {
	return a.maxZ - a.minZ
}

// GetCentroid calculates and returns the centroid (center point) of the AABB as (x, y, z) coordinates.
func (a *AABB) GetCentroid() (float64, float64, float64) {
	x := (a.minX + a.maxX) * 0.5
	y := (a.minY + a.maxY) * 0.5
	z := (a.minZ + a.maxZ) * 0.5
	return x, y, z
}

// GetSurfaceArea calculates and returns the total surface area of the axis-aligned bounding box (AABB).
func (a *AABB) GetSurfaceArea() float64 {
	w := a.maxX - a.minX
	h := a.maxY - a.minY
	d := a.maxZ - a.minZ
	out := 2.0 * ((w * h) + (w * d) + (h * d))
	return out
}

// GetSurfaceAreaMerged calculates the surface area of the bounding box formed by merging two AABBs.
func (a *AABB) GetSurfaceAreaMerged(other *AABB) float64 {
	minX := min(a.minX, other.minX)
	minY := min(a.minY, other.minY)
	minZ := min(a.minZ, other.minZ)
	maxX := max(a.maxX, other.maxX)
	maxY := max(a.maxY, other.maxY)
	maxZ := max(a.maxZ, other.maxZ)
	w := maxX - minX
	h := maxY - minY
	d := maxZ - minZ
	out := 2.0 * ((w * h) + (w * d) + (h * d))
	return out
}

// MergeInPlace updates the current AABB to encompass the union of the specified source and other AABBs.
func (a *AABB) MergeInPlace(src, other *AABB) {
	minX := min(src.minX, other.minX)
	minY := min(src.minY, other.minY)
	minZ := min(src.minZ, other.minZ)
	maxX := max(src.maxX, other.maxX)
	maxY := max(src.maxY, other.maxY)
	maxZ := max(src.maxZ, other.maxZ)
	a.Rebuild(minX, minY, minZ, maxX, maxY, maxZ)
}

// MergeSelf updates a to encompass both its current volume and other.
func (a *AABB) MergeSelf(other *AABB) {
	a.MergeInPlace(a, other)
}

// ExpandInPlace recalculates and updates the AABB by expanding it in all directions by the specified margin.
func (a *AABB) ExpandInPlace(src *AABB, margin float64) {
	minX := src.minX - margin
	minY := src.minY - margin
	minZ := src.minZ - margin
	maxX := src.maxX + margin
	maxY := src.maxY + margin
	maxZ := src.maxZ + margin
	a.Rebuild(minX, minY, minZ, maxX, maxY, maxZ)
}

// Contains checks if the given AABB is fully enclosed within the boundaries of the current AABB.
func (a *AABB) Contains(other *AABB) bool {
	return other.minX >= a.minX &&
		other.maxX <= a.maxX &&
		other.minY >= a.minY &&
		other.maxY <= a.maxY &&
		other.minZ >= a.minZ &&
		other.maxZ <= a.maxZ
}

// ContainsPoint2d checks if the given 2D point (px, py) lies within the bounds of the AABB instance.
func (a *AABB) ContainsPoint2d(px, py float64) bool {
	return a.maxX >= px &&
		a.minX <= px &&
		a.maxY >= py &&
		a.minY <= py
}

// ContainsPoint3d checks if the AABB contains the specified 3D point (px, py, pz) and returns true if it does.
func (a *AABB) ContainsPoint3d(px, py, pz float64) bool {
	return px >= a.minX &&
		px <= a.maxX &&
		py >= a.minY &&
		py <= a.maxY &&
		pz >= a.minZ &&
		pz <= a.maxZ
}

// Overlaps checks if the current AABB intersects with another AABB and returns true if an overlap exists.
func (a *AABB) Overlaps(other *AABB) bool {
	// y is deliberately first in the list of checks below as it is seen as more likely than things
	// collide on x,z but not on y than they do on y, thus we drop sooner on a y fail
	return a.maxX > other.minX &&
		a.minX < other.maxX &&
		a.maxY > other.minY &&
		a.minY < other.maxY &&
		a.maxZ > other.minZ &&
		a.minZ < other.maxZ
}

// IntersectInPlace updates the AABB in place to represent the intersection volume of the source and other AABB.
func (a *AABB) IntersectInPlace(src, other *AABB) {
	minX := max(src.minX, other.minX)
	minY := max(src.minY, other.minY)
	minZ := max(src.minZ, other.minZ)
	maxX := min(src.maxX, other.maxX)
	maxY := min(src.maxY, other.maxY)
	maxZ := min(src.maxZ, other.maxZ)
	a.Rebuild(minX, minY, minZ, maxX, maxY, maxZ)
}

// IntersectRay checks if a ray intersects the AABB and calculates the intersection distance if applicable.
func (a *AABB) IntersectRay(oX, oY, oZ, invDirX, invDirY, invDirZ float64) (float64, bool) {
	tMin, tMax := slabAxis(oX, a.minX, a.maxX, invDirX)

	tyMin, tyMax := slabAxis(oY, a.minY, a.maxY, invDirY)
	tMin = max(tMin, tyMin)
	tMax = min(tMax, tyMax)

	tzMin, tzMax := slabAxis(oZ, a.minZ, a.maxZ, invDirZ)
	tMin = max(tMin, tzMin)
	tMax = min(tMax, tzMax)

	// Intersezione valida se tMax >= tMin e il volume è davanti al raggio (tMax >= 0)
	if tMax >= max(tMin, 0.0) {
		return max(tMin, 0.0), true
	}
	return 0.0, false
}

// IntersectFrustum determines whether the AABB intersects with or is partially contained within the given Frustum.
func (a *AABB) IntersectFrustum(f *Frustum) bool {
	return intersectFrustumBounds(a.minX, a.minY, a.minZ, a.maxX, a.maxY, a.maxZ, f)
}
