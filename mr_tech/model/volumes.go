package model

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/streaming"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
)

// Volumes represents a collection of 3D or 2D world, utilizing a hierarchical spatial structure and caching for efficiency.
type Volumes struct {
	container *volumes.Volumes
	tree      *aabb.Tree
	cache     map[string]*volumes.Volume
	streamer  *streaming.WorldStreamer
}

// NewVolumes initializes a Volumes structure with a container of Volume instances and a cache for quick access by ID.
func NewVolumes(container *volumes.Volumes) *Volumes {
	if container == nil {
		container = volumes.NewVolumes(0)
	}
	cache := make(map[string]*volumes.Volume)
	for i := 0; i < container.Len(); i++ {
		sec := container.Get(i)
		if sec != nil {
			cache[sec.GetId()] = sec
		}
	}
	const fatMargin = 2.0
	vs := &Volumes{
		container: container,
		cache:     cache,
		tree:      aabb.NewTree(uint32(container.Len()), fatMargin),
	}
	return vs
}

// NewVolumesFromSlice initializes a Volumes structure from a slice of Volume instances.
func NewVolumesFromSlice(container []*volumes.Volume) *Volumes {
	return NewVolumes(volumes.NewVolumesFromSlice(container))
}

// Setup constructs a new AABB tree based on the current container and populates it with rebuilt location objects.
func (s *Volumes) Setup() error {
	for i := 0; i < s.container.Len(); i++ {
		volume := s.container.Get(i)
		if volume == nil {
			continue
		}
		if volume.Rebuild() {
			if s.streamer == nil {
				s.tree.InsertObject(volume)
			}
		}
	}
	return nil
}

// GetSizes returns the volume size metrics and whether they are available.
func (s *Volumes) GetSizes() (float64, float64, float64, float64, float64, float64, bool) {
	return s.tree.GetSizes()
}

// GetVolume retrieves a Volume from the cache using the provided unique identifier.
func (s *Volumes) GetVolume(id string) *volumes.Volume {
	return s.cache[id]
}

// GetVolumes returns all Volume objects managed by the Volumes instance.
func (s *Volumes) GetVolumes() *volumes.Volumes {
	return s.container
}

// Len returns the number of Volume objects contained within the Volumes container.
func (s *Volumes) Len() int {
	if s.container == nil {
		return 0
	}
	return s.container.Len()
}

// Query retrieves a list of world that overlap with the specified axis-aligned bounding box (AABB).
func (s *Volumes) Query(targetObj aabb.IObject) []*volumes.Volume {
	var target []*volumes.Volume
	s.tree.QueryOverlaps(targetObj, func(object aabb.IObject) bool {
		sector, ok := object.(*volumes.Volume)
		if !ok {
			return false
		}
		target = append(target, sector)
		return false
	})
	return target
}

// QueryCollisionCage evaluates 3D collision data within a given cage in one padded broadphase pass,
// populating both tight contact faces for Commit and the expanded static face cache for positional clamping.
func (s *Volumes) QueryCollisionCage(cage *collisions.Cage, maxOverlaps int) {
	lAABB := cage.GetAABB()
	oMinX, oMinY, oMinZ, oMaxX, oMaxY, oMaxZ := cage.StaticFacesBeginPaddedQuery(lAABB)
	counter := 0
	s.tree.QueryOverlaps(cage, func(object aabb.IObject) bool {
		vol := object.(*volumes.Volume)
		vol.QueryOverlaps(cage, func(otherEnt aabb.IObject) bool {
			rFace := otherEnt.(*volumes.Face)
			cage.StaticFacesAddCached(rFace)
			if counter <= maxOverlaps {
				fMinX, fMinY, fMinZ, fMaxX, fMaxY, fMaxZ := rFace.GetAABB().GetMinMax()
				if fMaxX >= oMinX && fMinX <= oMaxX && fMaxY >= oMinY && fMinY <= oMaxY && fMaxZ >= oMinZ && fMinZ <= oMaxZ {
					cage.AddFace(rFace, nil)
					counter++
				}
			}
			return false
		})
		return false
	})
	cage.StaticFacesEndPaddedQuery(lAABB, oMinX, oMinY, oMinZ, oMaxX, oMaxY, oMaxZ)
	cage.Commit(nil)
}

// populateStaticFaceCache queries solid world faces overlapping a temporarily padded clamp AABB into cage's static cache.
func (s *Volumes) populateStaticFaceCache(cage *collisions.Cage, lAABB *aabb.AABB) {
	oMinX, oMinY, oMinZ, oMaxX, oMaxY, oMaxZ := cage.StaticFacesBeginPaddedQuery(lAABB)
	s.tree.QueryOverlaps(cage, func(object aabb.IObject) bool {
		vol := object.(*volumes.Volume)
		vol.QueryOverlaps(cage, func(otherEnt aabb.IObject) bool {
			cage.StaticFacesAddCached(otherEnt.(*volumes.Face))
			return false
		})
		return false
	})
	cage.StaticFacesEndPaddedQuery(lAABB, oMinX, oMinY, oMinZ, oMaxX, oMaxY, oMaxZ)
}

// ClampStaticCage projects any entity moved or pushed during the step strictly outside solid world faces.
func (s *Volumes) ClampStaticCage(cage *collisions.Cage) {
	solver := cage.GetSolver()
	const maxPasses = 3

	for pass := 0; pass < maxPasses; pass++ {
		moved := false
		origCX, origCY, origCZ, origDX, origDY, origDZ, origTX, origTY, origTZ, lAABB := cage.StaticFacesBeginClamp()

		if !cage.StaticFacesHasCache(lAABB) {
			s.populateStaticFaceCache(cage, lAABB)
		}
		if solver.ClampCachedStaticFaces(lAABB) {
			moved = true
		}
		if solver.StaticFaceFlushClamp(lAABB) {
			moved = true
		}
		cage.StaticFacesEndClamp(origCX, origCY, origCZ, origDX, origDY, origDZ, origTX, origTY, origTZ)
		if !moved {
			break
		}
	}
	cage.StaticFacesCommitClamp()
}

// QueryFrustum performs a spatial query using a frustum, invoking the callback for each intersected object in the tree.
func (s *Volumes) QueryFrustum(frustum *aabb.Frustum, callback func(object aabb.IObject) bool) {
	s.tree.QueryFrustum(frustum, callback)
}

// QueryFrustumsMask traverses the volumes tree once across all frustums enabled in activeMask.
func (s *Volumes) QueryFrustumsMask(frustums *aabb.Frustums, activeMask uint32, callback func(object aabb.IObject, leafMask uint32) bool) {
	s.tree.QueryFrustumsMask(frustums, activeMask, callback)
}

// TreeVersion returns the spatial tree's monotonic mutation counter.
func (s *Volumes) TreeVersion() uint64 {
	return s.tree.Version()
}

// QueryRay performs a raycasting query starting from origin (oX, oY, oZ) in direction (dirX, dirY, dirZ) up to maxDistance.
// It invokes the callback for each intersected object, passing the object and intersection distance as arguments.
func (s *Volumes) QueryRay(oX, oY, oZ, dirX, dirY, dirZ float64, maxDistance float64, callback func(object aabb.IObject, distance float64) (float64, bool)) {
	s.tree.QueryRay(oX, oY, oZ, dirX, dirY, dirZ, maxDistance, callback)
}

// QueryRaySolid casts a ray against solid volume faces and returns the nearest hit distance, normal, and hit status.
func (s *Volumes) QueryRaySolid(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist float64) (float64, float64, float64, float64, bool) {
	closest := maxDist + 1.0
	//var hitDist float64
	var nx, ny, nz float64
	var hit bool

	s.tree.QueryRay(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist, func(obj aabb.IObject, d float64) (float64, bool) {
		vol, ok := obj.(*volumes.Volume)
		if !ok || vol == nil {
			return closest, false
		}

		facesTree := vol.GetFacesTree()
		if facesTree == nil {
			return closest, false
		}

		facesTree.QueryRay(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist, func(face aabb.IObject, fDist float64) (float64, bool) {
			fc, okFc := face.(*volumes.Face)
			if !okFc || fc == nil || !fc.IsSolid() {
				return closest, false
			}
			tHit, okHit := fc.IntersectRay(fromX, fromY, fromZ, dirX, dirY, dirZ, closest)
			if okHit && tHit < closest {
				closest = tHit
				fnx, fny, fnz := fc.GetNormal()
				nx, ny, nz = fnx, fny, fnz
				hit = true
				return closest, true
			}
			return closest, false
		})

		return closest, hit
	})

	if hit && closest <= maxDist {
		return closest, nx, ny, nz, true
	}
	return 0, 0, 0, 1, false
}

// QueryPoint identifies the 3D location and specific face at the given point (px, py, pz) in world coordinates.
func (s *Volumes) QueryPoint(px, py, pz float64) (*volumes.Volume, *volumes.Face) {
	var bestVol *volumes.Volume
	var bestFace *volumes.Face
	var minZDist = math.MaxFloat64
	// Broad-Phase Globale: troviamo i volumi il cui AABB 3D contiene il punto
	s.tree.QueryPoint3d(px, py, pz, func(object aabb.IObject) bool {
		volume := object.(*volumes.Volume)
		if bestVol == nil {
			bestVol = volume
		}
		// Broad-Phase Locale
		volume.GetFacesTree().QueryPoint2d(px, py, func(object aabb.IObject) bool {
			face := object.(*volumes.Face)
			if bestFace == nil {
				bestFace = face
			}
			normX, normY, normZ := face.GetNormal()
			// Filtro Topologico: Selezioniamo solo i pavimenti (Normal Z negativa)
			if normZ >= -0.001 {
				return false
			}
			// Proiezione 2D
			if face.PointInside2d(px, py) {
				// CALCOLO Z ESATTO SUL TRIANGOLO (Plane Equation)
				// Z = V.z - (Nx*(Px - V.x) + Ny*(Py - V.y)) / Nz
				v0X, v0Y, v0Z := face.Get0()
				floorZ := v0Z - (normX*(px-v0X)+normY*(py-v0Y))/normZ
				// Distanza verticale al pavimento
				zDist := pz - floorZ
				// Se il pavimento è SOTTO il player (o entro un piccolo margine di compenetrazione/step)
				// E se è il più vicino che abbiamo trovato finora
				if zDist >= -0.5 && zDist < minZDist {
					minZDist = zDist
					bestVol = volume
					bestFace = face
				}
				return false
			}
			return false
		})
		// Continuiamo sempre la query globale per coprire il caso di AABB di volumi sovrapposti
		return false
	})

	return bestVol, bestFace
}

// QueryAABB performs a spatial query, invoking the callback for each Volume that overlaps with the specified AABB.
func (s *Volumes) QueryAABB(targetObj aabb.IObject, callback func(vol *volumes.Volume)) {
	s.tree.QueryOverlaps(targetObj, func(object aabb.IObject) bool {
		if vol, ok := object.(*volumes.Volume); ok {
			callback(vol)
		}
		return false
	})
}

type deformQueryObj struct {
	box aabb.AABB
}

func (q *deformQueryObj) GetAABB() *aabb.AABB {
	return &q.box
}

// aabbObject wraps a raw AABB so it satisfies aabb.IObject for query helpers.
type aabbObject struct {
	box *aabb.AABB
}

func (o *aabbObject) GetAABB() *aabb.AABB {
	return o.box
}

// Deform applies an impulse deformation around impact to all overlapping deformable volumes in the spatial tree.
func (s *Volumes) Deform(impact, impulse geometry.XYZ, radius float64) bool {
	if radius <= 0 || math.IsNaN(radius) || math.IsInf(radius, 0) {
		return false
	}
	if impulse.X == 0 && impulse.Y == 0 && impulse.Z == 0 {
		return false
	}
	margin := max(radius*2.0, 16.0)
	q := deformQueryObj{box: aabb.MakeAABB()}
	q.box.Rebuild(
		impact.X-margin, impact.Y-margin, impact.Z-margin,
		impact.X+margin, impact.Y+margin, impact.Z+margin,
	)
	var buf [16]*volumes.Volume
	targets := buf[:0]
	s.tree.QueryOverlaps(&q, func(object aabb.IObject) bool {
		if vol, ok := object.(*volumes.Volume); ok && vol.IsDeformable() {
			targets = append(targets, vol)
		}
		return false
	})
	deformed := false
	for _, vol := range targets {
		if vol.Deform(impact, impulse, radius) {
			deformed = true
		}
	}
	return deformed
}

// EnableStreaming attaches an active WorldStreamer managing dynamic sector loading and unloading in this Volumes instance.
// If the internal spatial tree was already populated with all volumes, it is cleared so that the streamer has exclusive control.
func (s *Volumes) EnableStreaming(gridSize float64, loadRadius, unloadRadius, distantRadius int) *streaming.WorldStreamer {
	if s.streamer != nil {
		return s.streamer
	}
	s.tree.Clear()
	ws := streaming.NewWorldStreamer(s.tree, gridSize, loadRadius, unloadRadius, distantRadius)
	s.streamer = ws
	return ws
}

// SetStreamer explicitly assigns a custom WorldStreamer instance to this Volumes collection.
func (s *Volumes) SetStreamer(ws *streaming.WorldStreamer) {
	s.streamer = ws
	if ws != nil && ws.GetTree() != nil {
		s.tree = ws.GetTree()
	}
}

// GetStreamer returns the active WorldStreamer, or nil if open-world streaming is not enabled.
func (s *Volumes) GetStreamer() *streaming.WorldStreamer {
	return s.streamer
}

// HasStreamer returns true if world streaming is currently active.
func (s *Volumes) HasStreamer() bool {
	return s.streamer != nil
}

// GetTree returns the underlying active spatial tree used for broad-phase queries.
func (s *Volumes) GetTree() *aabb.Tree {
	return s.tree
}

// RegisterSector registers a configured sector directly into the active WorldStreamer.
func (s *Volumes) RegisterSector(sector *streaming.Sector) {
	if s.streamer != nil && sector != nil {
		s.streamer.RegisterSector(sector)
	}
}

// AutoSectorize automatically clusters all volumes in this collection into grid sectors of size cellSize
// and registers them with the WorldStreamer. If streaming is not yet active, it is enabled with default radii.
func (s *Volumes) AutoSectorize(cellSize float64) {
	if cellSize <= 0.0 {
		cellSize = 256.0
	}
	if s.streamer == nil {
		s.EnableStreaming(cellSize, 2, 3, 5)
	}

	if s.container == nil {
		return
	}
	for i := 0; i < s.container.Len(); i++ {
		vol := s.container.Get(i)
		if vol == nil {
			continue
		}
		box := vol.GetAABB()
		if box == nil {
			continue
		}
		midX, midY, _ := box.GetCentroid()

		coord := streaming.WorldToSector(midX, midY, cellSize)
		sec := s.streamer.GetSector(coord)
		if sec == nil {
			sec = streaming.NewSector(coord, cellSize)
			s.streamer.RegisterSector(sec)
		}
		sec.AddVolume(vol)
	}
}

// UpdateStreaming updates the streaming horizon around the specified viewer coordinates.
// If streaming is not enabled, this is a zero-cost no-op.
func (s *Volumes) UpdateStreaming(viewerX, viewerY, viewerZ float64) {
	if s.streamer != nil {
		s.streamer.Update(viewerX, viewerY, viewerZ)
	}
}

// ForceSyncStreaming synchronously updates the active streaming tree around the viewer coordinates.
func (s *Volumes) ForceSyncStreaming(viewerX, viewerY, viewerZ float64) {
	if s.streamer != nil {
		s.streamer.ForceSync(viewerX, viewerY, viewerZ)
	}
}
