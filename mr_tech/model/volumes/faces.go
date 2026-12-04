package volumes

import (
	"fmt"
	"math"
	"unsafe"

	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
	"github.com/markel1974/godoom/mr_tech/textures"
)

type edgeFaceRef struct {
	faceIdx int32
	edgeIdx uint8
}

type edgeAdjacency struct {
	refs  [2]edgeFaceRef
	count uint8
}

type adjFace struct {
	idx int32
	nx  float64
	ny  float64
	nz  float64
	ax  float64
	ay  float64
	az  float64
}

type smoothVertKey struct {
	x, y, z int64
}

func makeSmoothVertKey(p geometry.XYZ32) smoothVertKey {
	return smoothVertKey{
		x: int64(math.Round(float64(p.X) * 100.0)),
		y: int64(math.Round(float64(p.Y) * 100.0)),
		z: int64(math.Round(float64(p.Z) * 100.0)),
	}
}

// Faces stores a collection of Face values and accumulated geometric properties.
type Faces struct {
	tree             *aabb.Tree
	container        []*Face
	count            int
	cx, cy, cz       float64
	ixx, ixy, ixz    float64
	iyy, iyz, izz    float64
	minX, minY, minZ float64
	maxX, maxY, maxZ float64
	w, h, d          float64

	midpoints         map[EdgeKey]geometry.XYZ32
	displacements     map[VertexKey]geometry.XYZ32
	edgeAdj           map[EdgeKey]edgeAdjacency
	smoothHead        map[smoothVertKey]int32
	smoothNext        []int32
	adjFaceData       []adjFace
	nextFaces         []*Face
	discarded         []*Face
	hasTesselation    bool
	allowTessellate   bool
	version           uint64
	geomHash          uint64
	animatedMaterials map[*textures.Material]struct{}
	animatedHash      uint64
	renderHash        uint64
	renderHashVer     uint64
	renderHashReady   bool
}

// NewFaces creates a Faces collection sized to the given tree capacity.
// If fill is true, the collection length is initialized to initSize.
func NewFaces(tree *aabb.Tree, fill bool) *Faces {
	initSize := 0
	if tree != nil {
		initSize = int(tree.Capacity())
	}
	return NewFacesSized(tree, initSize, fill)
}

// NewFacesSized creates a Faces collection with an explicit initial slice capacity and optional tree.
// If fill is true, the collection length is initialized to initSize.
func NewFacesSized(tree *aabb.Tree, initSize int, fill bool) *Faces {
	if initSize < 0 {
		initSize = 0
	}
	count := 0
	if fill {
		count = initSize
	}
	return &Faces{
		tree:            tree,
		container:       make([]*Face, initSize),
		count:           count,
		midpoints:       nil,
		displacements:   nil,
		nextFaces:       nil,
		hasTesselation:  false,
		allowTessellate: true,
	}
}

// SetAllowTessellate enables or disables dynamic tessellation (subdivision) during deformation.
func (f *Faces) SetAllowTessellate(allow bool) {
	f.allowTessellate = allow
}

// IsAllowTessellate reports whether dynamic tessellation is allowed during deformation.
func (f *Faces) IsAllowTessellate() bool {
	return f.allowTessellate
}

// TessellateInit initializes tessellation caches for faces and marks tessellation state as ready.
func (f *Faces) TessellateInit() {
	if f.hasTesselation {
		return
	}
	f.midpoints = make(map[EdgeKey]geometry.XYZ32, 128)
	f.displacements = make(map[VertexKey]geometry.XYZ32, 128)
	f.edgeAdj = make(map[EdgeKey]edgeAdjacency, max(f.count*2, 128))
	f.smoothHead = make(map[smoothVertKey]int32, max(f.count*2, 128))
	f.nextFaces = make([]*Face, 0, f.count)
	f.hasTesselation = true
}

// GetVersion returns a monotonically increasing revision counter incremented when faces change.
func (f *Faces) GetVersion() uint64 {
	return f.version
}

// BumpVersion increments the faces revision counter to signal geometry updates.
func (f *Faces) BumpVersion() {
	f.version++
}

// ApplyCachedSummary sets precomputed face count, bounding extents, centroid, inertia tensor, and geometry hash,
// and increments the version counter.
func (f *Faces) ApplyCachedSummary(count int, minX, minY, minZ, maxX, maxY, maxZ, w, h, d, cx, cy, cz, ixx, ixy, ixz, iyy, iyz, izz float64, geomHash uint64) {
	f.count = count
	f.minX, f.minY, f.minZ = minX, minY, minZ
	f.maxX, f.maxY, f.maxZ = maxX, maxY, maxZ
	f.w, f.h, f.d = w, h, d
	f.cx, f.cy, f.cz = cx, cy, cz
	f.ixx, f.ixy, f.ixz = ixx, ixy, ixz
	f.iyy, f.iyz, f.izz = iyy, iyz, izz
	f.geomHash = geomHash
	f.version++
}

// GetGeomHash returns the structural and vertex fingerprint for sharing identical static GPU meshes.
func (f *Faces) GetGeomHash() uint64 {
	return f.geomHash
}

// GetRenderHash returns a content hash covering geometry revision, face identity, and animated material frames.
func (f *Faces) GetRenderHash() uint64 {
	if f.count == 0 {
		return 0
	}
	if !f.renderHashReady || f.renderHashVer != f.version {
		f.computeRenderHash()
	}
	return f.renderHash
}

// Rebuild recomputes cached bounds, normals, active edge masks, mass properties, and the spatial tree.
func (f *Faces) Rebuild() {
	f.RebuildAnimatedMaterials()
	f.RebuildGeometry()
	f.RebuildTree()
}

// RebuildAnimatedMaterials rebuilds the cached animated material list from non-nil faces.
func (f *Faces) RebuildAnimatedMaterials() {
	initialized := false
	var h uint64
	for i := 0; i < f.count; i++ {
		face := f.container[i]
		if face == nil || face.material == nil || !face.material.IsAnimated() {
			continue
		}
		if !initialized {
			if f.animatedMaterials == nil {
				f.animatedMaterials = make(map[*textures.Material]struct{}, f.count)
			} else {
				clear(f.animatedMaterials)
			}
			initialized = true
		}
		if _, ok := f.animatedMaterials[face.material]; ok {
			continue
		}
		f.animatedMaterials[face.material] = struct{}{}
		h = geometry.MixU64(h, geometry.MixUintptr(uintptr(unsafe.Pointer(face.material.GetCurrentFrame()))))
	}
	f.animatedHash = h
}

// RebuildGeometry recomputes cached bounds, normals, tangents, geometry hash, active edges, and mass properties
// without modifying the spatial AABB tree.
func (f *Faces) RebuildGeometry() {
	f.version++
	if f.count == 0 {
		f.minX, f.minY, f.minZ, f.maxX, f.maxY, f.maxZ = 0, 0, 0, 0, 0, 0
		f.w, f.h, f.d = 0, 0, 0
		f.cx, f.cy, f.cz = 0, 0, 0
		f.ixx, f.ixy, f.ixz, f.iyy, f.iyz, f.izz = 0, 0, 0, 0, 0, 0
		f.geomHash = 0
		return
	}
	f.minX, f.minY, f.minZ = math.MaxFloat64, math.MaxFloat64, math.MaxFloat64
	f.maxX, f.maxY, f.maxZ = -math.MaxFloat64, -math.MaxFloat64, -math.MaxFloat64
	for x := 0; x < f.count; x++ {
		face := f.container[x]
		face.rebuildBase()
		f.minX, f.minY, f.minZ, f.maxX, f.maxY, f.maxZ = face.GetMinMax(f.minX, f.minY, f.minZ, f.maxX, f.maxY, f.maxZ)
	}
	f.computeActiveEdges()
	f.computeVertexNormalsAndTangents(0.5)
	f.computeGeomHash()
	f.computeMassProperties()
	f.w = f.maxX - f.minX
	f.h = f.maxY - f.minY
	f.d = f.maxZ - f.minZ
}

// RebuildTree clears and repopulates the associated spatial AABB tree from the current faces
// without recomputing geometry properties or bumping the version counter.
func (f *Faces) RebuildTree() {
	if f.tree == nil {
		return
	}
	f.discarded = f.discarded[:0]
	if f.count > 0 {
		f.tree.EnsureCapacity(uint32(f.count * 2))
	}
	f.tree.Clear()
	for x := 0; x < f.count; x++ {
		if face := f.container[x]; face != nil {
			f.tree.InsertObject(face)
		}
	}
}

// SyncTree incrementally removes replaced split faces, updates modified leaves,
// and inserts newly subdivided faces into the owned spatial AABB tree.
func (f *Faces) SyncTree() {
	if f.tree == nil {
		return
	}
	if f.tree.IsEmpty() {
		f.RebuildTree()
		return
	}
	if f.count > 0 {
		f.tree.EnsureCapacity(uint32(f.count * 2))
	}
	for _, oldFace := range f.discarded {
		f.tree.RemoveObject(oldFace)
	}
	f.discarded = f.discarded[:0]
	for x := 0; x < f.count; x++ {
		face := f.container[x]
		if face == nil {
			continue
		}
		if f.tree.ContainsObject(face) {
			f.tree.UpdateObject(face)
		} else {
			f.tree.InsertObject(face)
		}
	}
}

// GetTree returns the AABB tree containing the faces.
func (f *Faces) GetTree() *aabb.Tree {
	return f.tree
}

// GetMin returns the cached minimum X, Y, and Z coordinates of the faces' bounding box.
func (f *Faces) GetMin() (float64, float64, float64) {
	return f.minX, f.minY, f.minZ
}

// GetMax returns the cached maximum X, Y, and Z coordinates of the faces' bounding box.
func (f *Faces) GetMax() (float64, float64, float64) {
	return f.maxX, f.maxY, f.maxZ
}

// GetMinMax returns the cached minimum and maximum X, Y, and Z coordinates.
func (f *Faces) GetMinMax() (float64, float64, float64, float64, float64, float64) {
	return f.minX, f.minY, f.minZ, f.maxX, f.maxY, f.maxZ
}

// GetSize returns the cached width, height, and depth of the faces' bounding box.
func (f *Faces) GetSize() (float64, float64, float64) {
	return f.w, f.h, f.d
}

// GetInertia returns the stored inertia tensor components for the faces.
func (f *Faces) GetInertia() (ixx, ixy, ixz, iyy, iyz, izz float64) {
	return f.ixx, f.ixy, f.ixz, f.iyy, f.iyz, f.izz
}

// GetCentroid returns the cached centroid coordinates of the faces.
func (f *Faces) GetCentroid() (float64, float64, float64) {
	return f.cx, f.cy, f.cz
}

// Len returns the number of faces in the collection.
func (f *Faces) Len() int {
	return f.count
}

// Add appends a face to the collection, growing the internal storage when needed.
func (f *Faces) Add(face *Face) {
	if f.count >= len(f.container) {
		newCap := f.count * 2
		if newCap == 0 {
			newCap = 1
		}
		newFaces := make([]*Face, newCap)
		copy(newFaces, f.container)
		f.container = newFaces
	}

	f.container[f.count] = face
	f.count++
	f.version++
}

// Set assigns face to the element at idx.
func (f *Faces) Set(idx int, face *Face) {
	f.container[idx] = face
	f.version++
}

// At returns the face stored at idx, or nil if idx is out of bounds.
func (f *Faces) At(idx int) *Face {
	if idx < 0 || idx >= len(f.container) {
		return nil
	}
	return f.container[idx]
}

// EnsureLen ensures the Faces container has at least targetLen elements, appending empty faces if needed.
func (f *Faces) EnsureLen(targetLen int) {
	for f.count < targetLen {
		f.Add(NewFaceEmpty(nil, [3]float64{}, [3]float64{}))
	}
}

// SetCount sets the active face count, keeping it within the container length.
func (f *Faces) SetCount(count int) {
	if count <= len(f.container) {
		if f.count != count {
			f.count = count
			f.version++
		}
	}
}

// Clear removes all faces from the collection.
func (f *Faces) Clear() {
	clear(f.animatedMaterials)
	if f.tree != nil {
		f.tree.Clear()
	}
	f.count = 0
	f.version++
}

// Deform applies an impulse around an impact point within the given radius and rebuilds geometry.
// Deform optionally syncs shared deformed tree data and reports whether deformation occurred.
func (f *Faces) Deform(impact geometry.XYZ, impulse geometry.XYZ, radius float64) bool {
	if !f.computeDeform(impact, impulse, radius) {
		return false
	}
	f.RebuildGeometry()
	return true
}

// Deform applies impulse to deformable vertices within radius of impact.
// Deform returns true when at least one vertex is displaced.
func (f *Faces) computeDeform(impact geometry.XYZ, impulse geometry.XYZ, radius float64) bool {
	if f.allowTessellate {
		// Quattro intervalli geometrici lungo il diametro d'impatto.
		targetEdge := radius * 0.45
		if targetEdge < deformMinEdge {
			targetEdge = deformMinEdge
		}
		if _, err := f.TessellateNear(impact, radius, targetEdge, deformMaxFaces); err != nil {
			return false
		}
	}
	f.TessellateInit()
	radiusSq := radius * radius

	clear(f.displacements)

	for i := 0; i < f.count; i++ {
		fc := f.container[i]
		if fc == nil || !fc.IsDeformable() || !fc.NearPoint(impact, radius) {
			continue
		}
		for _, p := range fc.tri.Points {
			key := MakeVertexKey(p)
			if _, exists := f.displacements[key]; exists {
				continue
			}
			dx := float64(p.X) - impact.X
			dy := float64(p.Y) - impact.Y
			dz := float64(p.Z) - impact.Z
			distSq := dx*dx + dy*dy + dz*dz
			if distSq >= radiusSq {
				continue
			}
			t := 1.0 - math.Sqrt(distSq)/radius
			factor := t * t * (3.0 - 2.0*t)
			f.displacements[key] = geometry.XYZ32{X: float32(impulse.X * factor), Y: float32(impulse.Y * factor), Z: float32(impulse.Z * factor)}
		}
	}

	// Fallback per triangoli grandi i cui vertici ricadono all'esterno del raggio d'impatto
	usedFallback := false
	if len(f.displacements) == 0 {
		usedFallback = true
		for i := 0; i < f.count; i++ {
			fc := f.container[i]
			if fc == nil || !fc.IsDeformable() {
				continue
			}
			w0, w1, w2, inside := fc.Barycentric(impact.X, impact.Y, impact.Z)
			if !inside {
				continue
			}
			p0x, p0y, p0z := fc.Get0()
			nx, ny, nz := fc.GetNormal()
			distPlane := math.Abs((impact.X-p0x)*nx + (impact.Y-p0y)*ny + (impact.Z-p0z)*nz)
			if distPlane > radius*2.0 && distPlane > 16.0 {
				continue
			}
			weights := [3]float64{w0 * w0, w1 * w1, w2 * w2}
			for j, weight := range weights {
				if weight <= 0 {
					continue
				}
				p := fc.tri.Points[j]
				key := MakeVertexKey(p)
				dx, dy, dz := impulse.X*weight, impulse.Y*weight, impulse.Z*weight
				displacement := geometry.XYZ32{X: float32(dx), Y: float32(dy), Z: float32(dz)}
				if existing, ok := f.displacements[key]; ok {
					if dx*dx+dy*dy+dz*dz > float64(existing.X)*float64(existing.X)+float64(existing.Y)*float64(existing.Y)+float64(existing.Z)*float64(existing.Z) {
						f.displacements[key] = displacement
					}
				} else {
					f.displacements[key] = displacement
				}
			}
		}
	}

	if len(f.displacements) == 0 {
		return false
	}

	// Prevent deep impulses from inverting or collapsing surface triangles facing the impulse,
	// without letting perpendicular side/edge faces freeze thin objects like doors or lifts.
	impLen := math.Sqrt(impulse.X*impulse.X + impulse.Y*impulse.Y + impulse.Z*impulse.Z)
	if impLen > 1e-9 {
		impDirX, impDirY, impDirZ := impulse.X/impLen, impulse.Y/impLen, impulse.Z/impLen
		const maxUnfoldPasses = 8
		for range maxUnfoldPasses {
			adjusted := false
			for i := 0; i < f.count; i++ {
				fc := f.container[i]
				if fc == nil || (!usedFallback && !fc.NearPoint(impact, radius)) {
					continue
				}
				oldN := fc.n
				if oldN.X == 0 && oldN.Y == 0 && oldN.Z == 0 {
					continue
				}
				if math.Abs(float64(oldN.X)*impDirX+float64(oldN.Y)*impDirY+float64(oldN.Z)*impDirZ) <= 0.25 {
					continue
				}
				var pts [3]geometry.XYZ32
				hasDisp := false
				for j := range geometry.Triangle3DPoints32 {
					p := fc.tri.Points[j]
					if d, ok := f.displacements[MakeVertexKey(p)]; ok {
						p.X += d.X
						p.Y += d.Y
						p.Z += d.Z
						hasDisp = true
					}
					pts[j] = p
				}
				if !hasDisp {
					continue
				}
				e1x, e1y, e1z := float64(pts[1].X-pts[0].X), float64(pts[1].Y-pts[0].Y), float64(pts[1].Z-pts[0].Z)
				e2x, e2y, e2z := float64(pts[2].X-pts[0].X), float64(pts[2].Y-pts[0].Y), float64(pts[2].Z-pts[0].Z)
				cx := e1y*e2z - e1z*e2y
				cy := e1z*e2x - e1x*e2z
				cz := e1x*e2y - e1y*e2x
				if cx*cx+cy*cy+cz*cz > 1e-12 && cx*float64(oldN.X)+cy*float64(oldN.Y)+cz*float64(oldN.Z) > 0 {
					continue
				}
				for j := range geometry.Triangle3DPoints32 {
					key := MakeVertexKey(fc.tri.Points[j])
					if d, ok := f.displacements[key]; ok {
						d.X *= 0.5
						d.Y *= 0.5
						d.Z *= 0.5
						f.displacements[key] = d
					}
				}
				adjusted = true
			}
			if !adjusted {
				break
			}
		}
	}

	// Aggiorna tutte le copie locali dei vertici condivisi.
	for i := 0; i < f.count; i++ {
		fc := f.container[i]
		if fc == nil || (!usedFallback && !fc.NearPoint(impact, radius)) {
			continue
		}
		for j := range geometry.Triangle3DPoints32 {
			p := &fc.tri.Points[j]
			if displacement, ok := f.displacements[MakeVertexKey(*p)]; ok {
				p.X += displacement.X
				p.Y += displacement.Y
				p.Z += displacement.Z
			}
		}
	}

	f.version++
	return true
}

// TessellateNear raffina localmente la mesh mantenendo la conformità dei lati.
// maxEdge è la lunghezza massima desiderata degli spigoli.
// maxFaces <= 0 disabilita il limite sul numero di facce.
func (f *Faces) TessellateNear(impact geometry.XYZ, radius, maxEdge float64, maxFaces int) (int, error) {
	if radius <= 0 || maxEdge <= 0 {
		return 0, fmt.Errorf("invalid tessellation parameters")
	}
	if maxEdge < deformMinEdge {
		maxEdge = deformMinEdge
	}

	midpoint := func(a, b geometry.XYZ32) geometry.XYZ32 {
		return geometry.XYZ32{X: (a.X + b.X) * 0.5, Y: (a.Y + b.Y) * 0.5, Z: (a.Z + b.Z) * 0.5}
	}

	distanceSquared := func(a, b geometry.XYZ32) float64 {
		dx := float64(a.X) - float64(b.X)
		dy := float64(a.Y) - float64(b.Y)
		dz := float64(a.Z) - float64(b.Z)
		return dx*dx + dy*dy + dz*dz
	}

	f.TessellateInit()

	initialCount := f.count
	maxEdgeSq := maxEdge * maxEdge
	searchRadius := radius + maxEdge
	searchRadiusSq := searchRadius * searchRadius
	coarseCut := searchRadius * 1.5
	if coarseCut < maxEdge {
		coarseCut = maxEdge
	}
	coarseCutSq := coarseCut * coarseCut

	for range deformMaxSubdivisionPasses {
		clear(f.midpoints)
		// individua gli spigoli da raffinare nella regione d'impatto.
		for i := 0; i < f.count; i++ {
			fc := f.container[i]
			if fc == nil || !fc.IsDeformable() {
				continue
			}
			if !fc.NearPoint(impact, searchRadius) {
				continue
			}
			p := fc.tri.Points
			if geometry.DistPointToTriangleSq(impact, p[0], p[1], p[2]) > searchRadiusSq {
				continue
			}
			edges := [3][2]geometry.XYZ32{{p[0], p[1]}, {p[1], p[2]}, {p[2], p[0]}}
			for _, edge := range edges {
				d2 := distanceSquared(edge[0], edge[1])
				// Non suddividere se lo spigolo è già più corto di deformMinEdge
				if d2 <= maxEdgeSq || d2 <= minEdgeSq {
					continue
				}
				if d2 <= coarseCutSq && geometry.DistPointToSegmentSq(impact, edge[0], edge[1]) > searchRadiusSq {
					continue
				}
				key := MakeEdgeKey(edge[0], edge[1])
				if _, exists := f.midpoints[key]; !exists {
					f.midpoints[key] = midpoint(edge[0], edge[1])
				}
			}
		}
		if len(f.midpoints) == 0 {
			break
		}
		// applica le suddivisioni a tutte le facce incidenti.
		f.nextFaces = f.nextFaces[:0]
		for i := 0; i < f.count; i++ {
			fc := f.container[i]
			if fc == nil {
				continue
			}
			p := fc.tri.Points
			var mask uint8
			var mab, mbc, mca geometry.XYZ32
			if m, ok := f.midpoints[MakeEdgeKey(p[0], p[1])]; ok {
				mask |= 1
				mab = m
			}
			if m, ok := f.midpoints[MakeEdgeKey(p[1], p[2])]; ok {
				mask |= 2
				mbc = m
			}
			if m, ok := f.midpoints[MakeEdgeKey(p[2], p[0])]; ok {
				mask |= 4
				mca = m
			}
			if mask == 0 {
				f.nextFaces = append(f.nextFaces, fc)
			} else {
				if fc.GetAABB().GetIndex() >= 0 {
					f.discarded = append(f.discarded, fc)
				}
				fc.appendSplitFaces(mask, mab, mbc, mca, &f.nextFaces)
			}
			if maxFaces > 0 && len(f.nextFaces) > maxFaces {
				return f.count - initialCount, fmt.Errorf("tessellation face limit exceeded: %d", maxFaces)
			}
		}
		f.container, f.nextFaces = f.nextFaces, f.container
		f.count = len(f.container)
	}
	return f.count - initialCount, nil
}

// computeVertexNormalsAndTangents averages area-weighted face normals at shared vertices
// when adjacent faces fall within the crease threshold (cosCrease = 0.5 -> ~60 deg),
// while preserving explicit artist vertex normals when already set.
func (f *Faces) computeVertexNormalsAndTangents(cosCrease float64) {
	if f.count <= 0 {
		return
	}
	needsSmooth := false
	if f.count > 1 {
		for i := 0; i < f.count; i++ {
			if fc := f.container[i]; fc != nil && !fc.hasExplicitNormals {
				needsSmooth = true
				break
			}
		}
	}
	if !needsSmooth {
		for i := 0; i < f.count; i++ {
			if fc := f.container[i]; fc != nil {
				fc.computeTangent()
			}
		}
		return
	}

	neededLinks := f.count * 3
	var smoothHead map[smoothVertKey]int32
	var smoothNext []int32
	var faceData []adjFace
	if f.hasTesselation {
		if f.smoothHead == nil {
			f.smoothHead = make(map[smoothVertKey]int32, f.count*2)
		} else {
			clear(f.smoothHead)
		}
		if cap(f.smoothNext) < neededLinks {
			f.smoothNext = make([]int32, neededLinks)
		}
		if cap(f.adjFaceData) < f.count {
			f.adjFaceData = make([]adjFace, f.count)
		}
		smoothHead = f.smoothHead
		smoothNext = f.smoothNext[:neededLinks]
		faceData = f.adjFaceData[:f.count]
	} else {
		smoothHead = make(map[smoothVertKey]int32, f.count*2)
		smoothNext = make([]int32, neededLinks)
		faceData = make([]adjFace, f.count)
	}

	for i := 0; i < f.count; i++ {
		fc := f.container[i]
		if fc == nil {
			continue
		}
		p0x, p0y, p0z := fc.Get0()
		p1x, p1y, p1z := fc.Get1()
		p2x, p2y, p2z := fc.Get2()
		e1x, e1y, e1z := p1x-p0x, p1y-p0y, p1z-p0z
		e2x, e2y, e2z := p2x-p0x, p2y-p0y, p2z-p0z
		ax := e1y*e2z - e1z*e2y
		ay := e1z*e2x - e1x*e2z
		az := e1x*e2y - e1y*e2x
		faceData[i] = adjFace{
			idx: int32(i),
			nx:  float64(fc.n.X), ny: float64(fc.n.Y), nz: float64(fc.n.Z),
			ax: ax, ay: ay, az: az,
		}
		for k := range 3 {
			key := makeSmoothVertKey(fc.tri.Points[k])
			slot := i*3 + k
			smoothNext[slot] = smoothHead[key]
			smoothHead[key] = int32(slot + 1)
		}
	}

	for i := 0; i < f.count; i++ {
		fc := f.container[i]
		if fc == nil {
			continue
		}
		if fc.hasExplicitNormals {
			fc.computeTangent()
			continue
		}
		fd := faceData[i]
		if fd.nx == 0 && fd.ny == 0 && fd.nz == 0 {
			fc.computeTangent()
			continue
		}
		for k := range 3 {
			key := makeSmoothVertKey(fc.tri.Points[k])
			var sx, sy, sz float64
			for cur := smoothHead[key]; cur > 0; cur = smoothNext[cur-1] {
				ofd := faceData[(cur-1)/3]
				if fd.nx*ofd.nx+fd.ny*ofd.ny+fd.nz*ofd.nz >= cosCrease {
					sx += ofd.ax
					sy += ofd.ay
					sz += ofd.az
				}
			}
			ptr := &fc.vertexNormals[k]
			ptr.X, ptr.Y, ptr.Z = NormalizeXYZ64(sx, sy, sz, fc.n.X, fc.n.Y, fc.n.Z)
		}
		fc.computeTangent()
	}
}

// computeMassProperties computes the centroid and unit-mass inertia tensor for the stored faces.
// It returns zero values when there are no faces, no valid face, or the signed volume is zero.
func (f *Faces) computeMassProperties() {
	if f.count == 0 {
		f.cx, f.cy, f.cz, f.ixx, f.ixy, f.ixz, f.iyy, f.iyz, f.izz = 0, 0, 0, 0, 0, 0, 0, 0, 0
		return
	}
	// Use a vertex as reference to improve numerical stability.
	refX, refY, refZ := f.container[0].GetPoint0()
	var volume6 float64
	// First moments.
	var mx, my, mz float64
	// Second moments matrix.
	var sxx, sxy, sxz float64
	var syy, syz, szz float64
	for i := 0; i < f.count; i++ {
		face := f.container[i]
		volume6, mx, my, mz, sxx, sxy, sxz, syy, syz, szz = rigid_body.CompileMassAccumulate(refX, refY, refZ, face, volume6, mx, my, mz, sxx, sxy, sxz, syy, syz, szz)
	}
	if volume6 == 0 {
		f.cx, f.cy, f.cz, f.ixx, f.ixy, f.ixz, f.iyy, f.iyz, f.izz = 0, 0, 0, 0, 0, 0, 0, 0, 0
		return
	}
	f.cx, f.cy, f.cz, f.ixx, f.ixy, f.ixz, f.iyy, f.iyz, f.izz = rigid_body.CompileMassFinalize(volume6, refX, refY, refZ, mx, my, mz, sxx, sxy, sxz, syy, syz, szz)
}

// computeActiveEdges classifies shared triangle edges within f as active (convex/boundary) or inactive (coplanar/concave)
// using a short-lived local adjacency map so no scratch buckets remain pinned after computation.
func (f *Faces) computeActiveEdges() {
	const coplanarCosThreshold = 0.9995
	const coplanarSinMax = 0.032
	const concaveSinMin = 1e-4

	for i := 0; i < f.count; i++ {
		if fc := f.container[i]; fc != nil {
			fc.activeEdges = EdgeAllActive
		}
	}

	if f.count < 2 {
		return
	}
	var edgeAdj map[EdgeKey]edgeAdjacency
	if f.hasTesselation {
		if f.edgeAdj == nil {
			f.edgeAdj = make(map[EdgeKey]edgeAdjacency, f.count*2)
		} else {
			clear(f.edgeAdj)
		}
		edgeAdj = f.edgeAdj
	} else {
		edgeAdj = make(map[EdgeKey]edgeAdjacency, f.count*2)
	}

	for i := 0; i < f.count; i++ {
		fc := f.container[i]
		if !fc.CanOccludeEdge() {
			continue
		}
		p := fc.tri.Points
		keys := [3]EdgeKey{MakeEdgeKey(p[0], p[1]), MakeEdgeKey(p[1], p[2]), MakeEdgeKey(p[2], p[0])}
		for eIdx := range uint8(3) {
			key := keys[eIdx]
			adj := edgeAdj[key]
			if adj.count < 2 {
				adj.refs[adj.count] = edgeFaceRef{faceIdx: int32(i), edgeIdx: eIdx}
			}
			if adj.count < 255 {
				adj.count++
			}
			edgeAdj[key] = adj
		}
	}

	for _, adj := range edgeAdj {
		if adj.count != 2 {
			continue
		}
		refA := adj.refs[0]
		refB := adj.refs[1]
		fa := f.container[refA.faceIdx]
		fb := f.container[refB.faceIdx]
		if fa == fb {
			continue
		}
		if (fa.material == nil) != (fb.material == nil) {
			continue
		}
		pA, _, oppA := fa.GetEdgePoints(int(refA.edgeIdx))
		_, _, oppB := fb.GetEdgePoints(int(refB.edgeIdx))

		cosAngle := float64(fa.n.X)*float64(fb.n.X) + float64(fa.n.Y)*float64(fb.n.Y) + float64(fa.n.Z)*float64(fb.n.Z)
		sinB := geometry.SinToPlane(oppB, pA, fa.n)
		sinA := geometry.SinToPlane(oppA, pA, fb.n)

		coplanar := cosAngle >= coplanarCosThreshold && math.Abs(sinB) <= coplanarSinMax && math.Abs(sinA) <= coplanarSinMax
		concave := sinB > concaveSinMin && sinA > concaveSinMin
		if coplanar || concave {
			fa.SetEdgeActive(int(refA.edgeIdx), false)
			fb.SetEdgeActive(int(refB.edgeIdx), false)
		}
	}
}

// computeGeomHash updates the cached geometry hash from face vertices, UVs, normals, lightmaps, and material names.
func (f *Faces) computeGeomHash() {
	h := geometry.MixU32(geometry.HashOffset64, uint32(f.count))
	for i := 0; i < f.count; i++ {
		fc := f.container[i]
		if fc == nil {
			continue
		}
		for k := range 3 {
			p := &fc.tri.Points[k]
			h = geometry.MixF32(h, p.X)
			h = geometry.MixF32(h, p.Y)
			h = geometry.MixF32(h, p.Z)
			h = geometry.MixF32(h, fc.u[k])
			h = geometry.MixF32(h, fc.v[k])
			h = geometry.MixF32(h, fc.vertexNormals[k].X)
			h = geometry.MixF32(h, fc.vertexNormals[k].Y)
			h = geometry.MixF32(h, fc.vertexNormals[k].Z)
		}
		h = geometry.MixU32(h, uint32(fc.lightmapID))
		if fc.material != nil {
			h = geometry.MixStr(h, fc.material.GetName())
		}
	}
	f.geomHash = h
}

// computeRenderHash updates the cached render hash from face state, geometry, and animated material frames.
func (f *Faces) computeRenderHash() {
	h := geometry.MixUintptr(uintptr(unsafe.Pointer(f)))
	h = geometry.MixU64(h, f.version)
	h = geometry.MixU64(h, f.geomHash)
	h = geometry.MixU64(h, uint64(f.count))
	h = geometry.MixU64(h, f.animatedHash)
	if h == 0 {
		h = 1
	}
	f.renderHash = h
	f.renderHashVer = f.version
	f.renderHashReady = true
}
