package collisions

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/physics/aabb"
)

// BucketSize defines the size of a single bucket, calculated as BucketFloor + 1.
const BucketSize = BucketFloor + 1

// FacesPerBucket specifies the initial preallocated number of manifold/face entries per bucket.
const FacesPerBucket = 16

// warmStartFactor controls the fraction of previous-frame impulses carried over to persistent contacts.
const warmStartFactor = 0.80

// maxPushQueue caps unique remote cages expanded during a single iterative DFS push-chain check.
const maxPushQueue = 64

// noEntityId marks an absent entity ID in push-chain tracking (valid entity IDs start at 0).
const noEntityId = ^uint64(0)

// minEntityIndexThreshold is the containerCounter at which Bucket switches from
// linear entity scans to open-addressing index maps (see indexMap).
const minEntityIndexThreshold = 16

// indexMap is a power-of-two open-addressing map from uint64 to int, embedded by
// value in Bucket and preallocated at construction so runtime use is zero-alloc
// in the common case. It grows (doubling capacity) when the load factor reaches
// 0.5, so crowded buckets never stall the probe sequence.
// Keys equal to emptyKey are treated as unused slots.
type indexMap struct {
	keys  []uint64
	vals  []int
	mask  uint64
	count int // number of live (non-empty, non-tombstone) keys
}

// emptyKey is the sentinel marking unused slots in indexMap.
const emptyKey = noEntityId

// newIndexMap creates an indexMap with cap slots (rounded up to a power of two),
// all initialized to the empty-key sentinel.
func newIndexMap(cap int) indexMap {
	size := 8
	for size < cap {
		size *= 2
	}
	return indexMap{
		keys: make([]uint64, size),
		vals: make([]int, size),
		mask: uint64(size - 1),
	}
}

// indexOf returns the slot for key in the probe sequence.
func (m *indexMap) indexOf(key uint64) uint64 {
	h := key * 0x9E3779B97F4A7C15
	i := uint64(h>>40) & m.mask
	for {
		if m.keys[i] == key {
			return i
		}
		if m.keys[i] == emptyKey {
			return i
		}
		i = (i + 1) & m.mask
	}
}

// grow doubles the map capacity and rehashes all live keys into the new slots.
// It is called from set when the load factor reaches 0.5, keeping the probe
// sequence bounded. The allocation happens at most once per capacity doubling,
// so a steady workload stays zero-alloc after the first growth.
func (m *indexMap) grow() {
	oldSize := len(m.keys)
	newSize := oldSize * 2
	newKeys := make([]uint64, newSize)
	newVals := make([]int, newSize)
	for i := range newKeys {
		newKeys[i] = emptyKey
	}
	oldMask := m.mask
	for i := 0; i <= int(oldMask); i++ {
		k := m.keys[i]
		if k == emptyKey || k == tombstoneKey {
			continue
		}
		h := k * 0x9E3779B97F4A7C15
		j := uint64(h>>40) & uint64(newSize-1)
		for newKeys[j] != emptyKey {
			j = (j + 1) & uint64(newSize-1)
		}
		newKeys[j] = k
		newVals[j] = m.vals[i]
	}
	m.keys = newKeys
	m.vals = newVals
	m.mask = uint64(newSize - 1)
}

// get returns the value stored for key, or false when key is absent.
func (m *indexMap) get(key uint64) (int, bool) {
	i := m.indexOf(key)
	if m.keys[i] == emptyKey {
		return 0, false
	}
	return m.vals[i], true
}

// set inserts or updates key to val, growing the map first when the live-key
// count would push the load factor to 0.5 or higher. Updates of existing keys
// never grow.
func (m *indexMap) set(key uint64, val int) {
	i := m.indexOf(key)
	if m.keys[i] == emptyKey || m.keys[i] == tombstoneKey {
		// New live key: grow if the load factor would reach 0.5.
		if m.count*2 >= len(m.keys) {
			m.grow()
			i = m.indexOf(key)
		}
		m.count++
	}
	m.keys[i] = key
	m.vals[i] = val
}

// del removes key from the map. tombstone marks the slot so probe sequences stay
// intact; rebuild clears accumulated tombstones.
func (m *indexMap) del(key uint64) {
	i := m.indexOf(key)
	if m.keys[i] == emptyKey {
		return
	}
	if m.keys[i] != tombstoneKey {
		m.count--
	}
	m.keys[i] = tombstoneKey
}

// tombstoneKey marks deleted slots; distinct from both emptyKey and any real
// entity ID (valid IDs start at 0, noEntityId is the empty sentinel).
const tombstoneKey = ^uint64(0) - 1

// reset clears the map to all-empty in O(capacity); called on Rebuild, which
// already resets the entry pools, so no per-frame allocation is introduced.
// The capacity is preserved across frames so a bucket that grew once stays
// zero-alloc for subsequent frames.
func (m *indexMap) reset() {
	for i := range m.keys {
		m.keys[i] = emptyKey
	}
	m.count = 0
}

// Bucket holds collision data for a specific bucket, using double-buffered Entry pointer pools for zero-copy warm starting.
type Bucket struct {
	bucket           BucketType
	currPool         []*Entry
	prevPool         []*Entry
	containerCounter int
	prevCount        int
	// entityIndex maps right-cage entity IDs to the first pool entry holding that
	// entity (dynamic entries only). It is rebuilt incrementally inside Add, so
	// lookups stay O(1) even in crowded buckets; below minEntityIndexThreshold the
	// maps are ignored and linear scans are used instead.
	entityIndex        indexMap
	staticPlaneKeys    indexMap
	indexActive        bool
	inelasticCount     int
	dynamicCount       int
	warmCandidateValid bool
	warmCandidateId    uint64
	warmCandidateCount int
	warmCandidateList  [16]int
	cache              BucketCache
}

// NewBucket creates a new Bucket for a given BucketType, preallocating its double-buffered Entry pools.
func NewBucket(bucket BucketType) *Bucket {
	b := &Bucket{
		bucket:          bucket,
		currPool:        make([]*Entry, FacesPerBucket),
		prevPool:        make([]*Entry, FacesPerBucket),
		entityIndex:     newIndexMap(64),
		staticPlaneKeys: newIndexMap(64),
	}
	for i := 0; i < FacesPerBucket; i++ {
		b.currPool[i] = NewCageEntry()
		b.prevPool[i] = NewCageEntry()
	}
	return b
}

// Rebuild swaps current and previous Entry pools in O(1) without copying and resets containerCounter to 0.
func (b *Bucket) Rebuild() {
	b.currPool, b.prevPool = b.prevPool, b.currPool
	b.prevCount = b.containerCounter
	b.containerCounter = 0
	b.inelasticCount = 0
	b.dynamicCount = 0
	b.warmCandidateValid = false
	b.warmCandidateCount = 0
	b.entityIndex.reset()
	b.staticPlaneKeys.reset()
	b.indexActive = false
	b.cache.Reset()
}

// growCurrPool doubles currPool capacity while keeping existing Entry pointers stable.
func (b *Bucket) growCurrPool() {
	oldLen := len(b.currPool)
	newLen := oldLen * 2
	if newLen < FacesPerBucket {
		newLen = FacesPerBucket
	}
	next := make([]*Entry, newLen)
	copy(next, b.currPool)
	for i := oldLen; i < newLen; i++ {
		next[i] = NewCageEntry()
	}
	b.currPool = next
}

// Count returns the total number of entries currently stored in the Bucket.
func (b *Bucket) Count() int {
	return b.containerCounter
}

// RemoveEntry swaps target out of the active pool while preserving all preallocated Entry buffers.
func (b *Bucket) RemoveEntry(target *Entry) bool {
	for i := 0; i < b.containerCounter; i++ {
		if b.currPool[i] == target {
			b.countEntry(target, -1)
			b.cache.ClearPenetrable()
			last := b.containerCounter - 1
			if b.indexActive && target.rCage != nil {
				b.removeEntityIndex(target, i, last)
			}
			b.currPool[i], b.currPool[last] = b.currPool[last], b.currPool[i]
			b.containerCounter = last
			return true
		}
	}
	return false
}

// removeEntityIndex repairs the entity index after entry at index i was swapped
// with the entry at index last and removed from the active pool.
func (b *Bucket) removeEntityIndex(entry *Entry, i, last int) {
	id := entry.rCage.GetEntity().GetId()
	if v, ok := b.entityIndex.get(id); ok && b.currPool[v] == entry {
		b.entityIndex.del(id)
		return
	}
	if i == last {
		return
	}
	moved := b.currPool[last]
	if moved.rCage != nil {
		if v, ok := b.entityIndex.get(moved.rCage.GetEntity().GetId()); ok && b.currPool[v] == moved {
			b.entityIndex.set(moved.rCage.GetEntity().GetId(), i)
		}
	}
}

// syncEntityIndex rebuilds the dynamic entity index from the active pool. It is
// called only once per frame, when containerCounter first crosses the index
// threshold, so the amortized cost stays O(entries) per frame with zero allocs.
func (b *Bucket) syncEntityIndex() {
	b.entityIndex.reset()
	b.indexActive = true
	for i := 0; i < b.containerCounter; i++ {
		e := b.currPool[i]
		if e.rCage == nil {
			continue
		}
		b.entityIndex.set(e.rCage.GetEntity().GetId(), i)
	}
}

// indexDynamicMatch reports whether the bucket already holds a dynamic entry for
// entityId whose contact point lies within planeEpsilon of (p0x,p0y,p0z). It uses
// the entity index when active and falls back to a full scan otherwise. The
// returned entry index is valid only when matched is true.
func (b *Bucket) indexDynamicMatch(entityId uint64, p0x, p0y, p0z float64) (int, bool) {
	epsSq := planeEpsilon * planeEpsilon
	if b.indexActive {
		if idx, ok := b.entityIndex.get(entityId); ok {
			e := b.currPool[idx]
			if e.rCage != nil && e.rCage.GetEntity().GetId() == entityId {
				dx := p0x - e.p0X
				dy := p0y - e.p0Y
				dz := p0z - e.p0Z
				if dx*dx+dy*dy+dz*dz < epsSq {
					return idx, true
				}
			}
		}
		return 0, false
	}
	for i := 0; i < b.containerCounter; i++ {
		e := b.currPool[i]
		if e.rCage == nil || e.rCage.GetEntity().GetId() != entityId {
			continue
		}
		dx := p0x - e.p0X
		dy := p0y - e.p0Y
		dz := p0z - e.p0Z
		if dx*dx+dy*dy+dz*dz < epsSq {
			return i, true
		}
	}
	return 0, false
}

// countEntry adjusts the bucket's inelastic or dynamic entry counters by delta based on the entry impact type.
func (b *Bucket) countEntry(e *Entry, delta int) {
	if e.iMode == ImpactInelastic {
		b.inelasticCount += delta
	} else if e.rCage != nil {
		b.dynamicCount += delta
	} else if e.iMode != ImpactStep {
		b.inelasticCount += delta
	}
}

// rebuildEntry rebuilds an entry, updates bucket counters for its impact type, and clears cached penetrability.
func (b *Bucket) rebuildEntry(target *Entry, bucket BucketType, lCage *Cage, rCage *Cage, rFace IFace, dist, penetration, normalX, normalY, normalZ, p0x, p0y, p0z float64, maxZ float64, iMode ImpactMode) {
	b.countEntry(target, -1)
	target.Rebuild(bucket, lCage, rCage, rFace, dist, penetration, normalX, normalY, normalZ, p0x, p0y, p0z, maxZ, iMode)
	b.countEntry(target, 1)
	b.cache.ClearPenetrable()
}

// HasEntryFor reports whether the Bucket currently holds an active dynamic entry for entityId.
func (b *Bucket) HasEntryFor(entityId uint64) bool {
	if b.indexActive {
		idx, ok := b.entityIndex.get(entityId)
		return ok && b.currPool[idx].rCage != nil
	}
	for i := 0; i < b.containerCounter; i++ {
		if rCage := b.currPool[i].rCage; rCage != nil && rCage.GetEntity().GetId() == entityId {
			return true
		}
	}
	return false
}

// extractDynamicRemoteId returns the remote dynamic entity ID for entry.
// It reports blocked for inelastic impacts or non-step static impacts, and ok when an ID was found.
func extractDynamicRemoteId(entry *Entry) (rId uint64, blocked bool, ok bool) {
	if entry == nil {
		return 0, false, false
	}
	if entry.iMode == ImpactInelastic {
		return 0, true, false
	}
	if entry.rCage == nil {
		return 0, entry.iMode != ImpactStep, false
	}
	rEnt := entry.rCage.GetEntity()
	if rEnt == nil {
		return 0, false, false
	}
	return rEnt.GetId(), false, true
}

// Penetrable reports whether this bucket can yield to a push from the given entity within the recursion depth.
func (b *Bucket) Penetrable(from uint64, depth int) bool {
	if b.inelasticCount > 0 {
		return false
	}
	if b.dynamicCount == 0 {
		return true
	}
	if depth >= maxPushDepth {
		// Conservative: the push chain may continue beyond the depth budget and be
		// blocked further down (e.g. a long pile pressed against a wall). Treating it
		// as yieldable here produces false positives that cause chain penetration.
		return false
	}
	if ok, val := b.cache.Check(from, depth); ok {
		return val
	}
	selfId := noEntityId
	if b.containerCounter > 0 {
		if e := b.currPool[0]; e != nil && e.lCage != nil {
			if ent := e.lCage.GetEntity(); ent != nil {
				selfId = ent.GetId()
			}
		}
	}
	res := b.doPenetrable(depth, from, selfId)
	b.cache.Store(from, depth, res)
	return res
}

// doPenetrable reports whether this bucket and chained remote buckets can yield within the push depth limit.
// It runs a zero-allocation shallow scan first and falls back to an iterative BFS only for deeper multi-body chains.
func (b *Bucket) doPenetrable(depth int, seen1, seen2 uint64) bool {
	if b.inelasticCount > 0 {
		return false
	}
	if b.dynamicCount == 0 {
		return true
	}
	if depth >= maxPushDepth {
		// Conservative truncation: unverified dynamic chain ahead, assume blocked.
		return false
	}

	hasDeep := false
	nextDepth := depth + 1
	checkGrandchildren := nextDepth+1 < maxPushDepth
	prevRId := noEntityId

	for i := 0; i < b.containerCounter; i++ {
		entry := b.currPool[i]
		rId, blocked, ok := extractDynamicRemoteId(entry)
		if blocked {
			return false
		}
		if !ok || rId == prevRId {
			continue
		}
		if rId == seen1 || rId == seen2 {
			return false
		}
		prevRId = rId
		nextB := entry.rCage.buckets[entry.bucket]
		if nextB == nil {
			continue
		}
		if nextB.inelasticCount > 0 {
			return false
		}
		if nextB.dynamicCount == 0 {
			// Terminal free child: chain ends here even at max depth.
			continue
		}
		if nextDepth >= maxPushDepth {
			// Conservative: unverified dynamic chain ahead, assume blocked.
			return false
		}
		if checkGrandchildren {
			hasDeep = true
		}
	}
	if !hasDeep {
		return true
	}
	return b.dfsPenetrable(depth, seen1, seen2)
}

// dfsPenetrable reports whether the bucket's dynamic push chain can yield within maxPushDepth without cycles or blocking surfaces.
func (b *Bucket) dfsPenetrable(startDepth int, seen1, seen2 uint64) bool {
	if b.inelasticCount > 0 {
		return false
	}
	if startDepth+1 >= maxPushDepth {
		// Conservative: chain continues beyond budget, assume blocked.
		return false
	}

	const (
		visActive uint8 = 1
		visSafe   uint8 = 2
	)

	var visId [maxPushQueue]uint64
	var visState [maxPushQueue]uint8
	var visDepth [maxPushQueue]uint8
	visCount := 0
	if seen1 != noEntityId {
		visId[visCount] = seen1
		visState[visCount] = visActive
		visCount++
	}
	if seen2 != noEntityId && seen2 != seen1 {
		visId[visCount] = seen2
		visState[visCount] = visActive
		visCount++
	}

	var stackBucket [maxPushDepth]*Bucket
	var stackDepth [maxPushDepth]uint8
	var stackIdx [maxPushDepth]int
	var stackPrevRId [maxPushDepth]uint64
	var stackNodeId [maxPushDepth]uint64
	var stackVisSlot [maxPushDepth]int8

	sp := 0
	stackBucket[0] = b
	stackDepth[0] = uint8(startDepth)
	stackIdx[0] = 0
	stackPrevRId[0] = noEntityId
	stackNodeId[0] = seen2
	stackVisSlot[0] = -1

	for sp >= 0 {
		curr := stackBucket[sp]
		i := stackIdx[sp]
		if i >= curr.containerCounter {
			if slot := stackVisSlot[sp]; slot >= 0 {
				visState[slot] = visSafe
				visDepth[slot] = stackDepth[sp]
			}
			sp--
			continue
		}
		stackIdx[sp] = i + 1

		entry := curr.currPool[i]
		rId, blocked, ok := extractDynamicRemoteId(entry)
		if blocked {
			return false
		}
		if !ok || rId == stackPrevRId[sp] {
			continue
		}
		stackPrevRId[sp] = rId

		if rId == seen1 {
			return false
		}
		for f := 0; f <= sp; f++ {
			if stackNodeId[f] == rId {
				return false
			}
		}

		visIdx := -1
		for s := 0; s < visCount; s++ {
			if visId[s] == rId {
				if visState[s] == visActive {
					return false
				}
				visIdx = s
				break
			}
		}
		nextDepth := int(stackDepth[sp]) + 1
		if visIdx >= 0 && int(visDepth[visIdx]) <= nextDepth {
			continue
		}

		nextB := entry.rCage.buckets[entry.bucket]
		if nextB == nil {
			continue
		}
		if nextB.inelasticCount > 0 {
			return false
		}
		if nextB.dynamicCount == 0 {
			// Terminal free child: chain ends here even at max depth.
			if visIdx >= 0 {
				visState[visIdx] = visSafe
				visDepth[visIdx] = uint8(nextDepth)
			} else if visCount < maxPushQueue {
				visId[visCount] = rId
				visState[visCount] = visSafe
				visDepth[visCount] = uint8(nextDepth)
				visCount++
			}
			continue
		}
		if nextDepth >= maxPushDepth || nextDepth+1 >= maxPushDepth || sp+1 >= maxPushDepth {
			// Conservative: unverified dynamic chain ahead, assume blocked.
			return false
		}

		var childSlot int8 = -1
		if visIdx >= 0 {
			visState[visIdx] = visActive
			childSlot = int8(visIdx)
		} else if visCount < maxPushQueue {
			visId[visCount] = rId
			visState[visCount] = visActive
			childSlot = int8(visCount)
			visCount++
		}

		sp++
		stackBucket[sp] = nextB
		stackDepth[sp] = uint8(nextDepth)
		stackIdx[sp] = 0
		stackPrevRId[sp] = noEntityId
		stackNodeId[sp] = rId
		stackVisSlot[sp] = childSlot
	}
	return true
}

// Add inserts or updates a collision entry in the bucket based on specific conditions, ensuring deduplication and prioritization.
func (b *Bucket) Add(bucket BucketType, lCage *Cage, rCage *Cage, rFace IFace, dist, penetration, normalX, normalY, normalZ, p0x, p0y, p0z float64, maxZ float64, iMode ImpactMode) *Entry {
	var coplanar [aabb.MaxManifoldPoints]int
	coplanarCount := 0
	var mergeDistSq float64
	if rCage == nil {
		minExt := math.Min(lCage.eRadX, math.Min(lCage.eRadY, lCage.eRadZ))
		mergeDist := math.Min(0.5, math.Max(planeEpsilon, minExt*0.1))
		mergeDistSq = mergeDist * mergeDist
	}

	// Deduplicate coincident dynamic contact points for the same body, preserving up to 4 manifold corners.
	// Checked once before the pool scan via the entity index (O(1) when active,
	// linear fallback otherwise) so the loop below only handles static dedup.
	if rCage != nil {
		if existing := b.dynamicDedupMatch(rCage.GetEntity().GetId(), p0x, p0y, p0z); existing != nil {
			if penetration > existing.penetration {
				b.rebuildKeepingWarm(existing, bucket, lCage, rCage, rFace, dist, penetration, normalX, normalY, normalZ, p0x, p0y, p0z, maxZ, iMode)
			}
			return nil
		}
	}

	for i := 0; i < b.containerCounter; i++ {
		existing := b.currPool[i]
		// Coplanar static manifold deduplication: preserve up to MaxManifoldPoints distinct support points per static plane.
		if rCage == nil && existing.rCage == nil {
			if dot := (normalX * existing.nX) + (normalY * existing.nY) + (normalZ * existing.nZ); dot > 0.999 {
				planeDistance := math.Abs((p0x-existing.p0X)*existing.nX + (p0y-existing.p0Y)*existing.nY + (p0z-existing.p0Z)*existing.nZ)
				if planeDistance < planeEpsilon {
					// Solid walls/floors take single-entry priority over step-ups; step-ups stay single-entry per plane.
					if existing.iMode == ImpactStep && iMode == ImpactInelastic {
						b.rebuildKeepingWarm(existing, bucket, lCage, rCage, rFace, dist, penetration, normalX, normalY, normalZ, p0x, p0y, p0z, maxZ, iMode)
						return nil
					}
					if existing.iMode == ImpactInelastic && iMode == ImpactStep {
						return nil
					}
					if iMode == ImpactStep {
						if penetration > existing.penetration || (math.Abs(penetration-existing.penetration) <= planeEpsilon && maxZ > existing.maxZ) {
							b.rebuildKeepingWarm(existing, bucket, lCage, rCage, rFace, dist, penetration, normalX, normalY, normalZ, p0x, p0y, p0z, maxZ, iMode)
						}
						return nil
					}
					dx := p0x - existing.p0X
					dy := p0y - existing.p0Y
					dz := p0z - existing.p0Z
					if dx*dx+dy*dy+dz*dz < mergeDistSq {
						if penetration > existing.penetration {
							b.rebuildKeepingWarm(existing, bucket, lCage, rCage, rFace, dist, penetration, normalX, normalY, normalZ, p0x, p0y, p0z, maxZ, iMode)
						}
						return nil
					}
					if coplanarCount < len(coplanar) {
						coplanar[coplanarCount] = i
						coplanarCount++
					}
				}
			}
		}
	}

	if rCage == nil && coplanarCount >= aabb.MaxManifoldPoints {
		b.replaceCoplanarManifold(&coplanar, coplanarCount, bucket, lCage, rFace, dist, penetration, normalX, normalY, normalZ, p0x, p0y, p0z, maxZ, iMode)
		return nil
	}

	// Insert into the reusable pool, growing lazily when exceeding the initial capacity.
	if b.containerCounter >= len(b.currPool) {
		b.growCurrPool()
	}
	target := b.currPool[b.containerCounter]
	target.Rebuild(bucket, lCage, rCage, rFace, dist, penetration, normalX, normalY, normalZ, p0x, p0y, p0z, maxZ, iMode)
	b.countEntry(target, 1)
	b.cache.ClearPenetrable()
	b.matchWarmStart(target)
	b.containerCounter++
	// Activate the entity index once the bucket gets crowded, so subsequent
	// dynamic dedup and HasEntryFor lookups stay O(1). Below the threshold the
	// linear scan is cheaper and the index fields stay dormant.
	if rCage != nil && !b.indexActive && b.containerCounter >= minEntityIndexThreshold {
		b.syncEntityIndex()
	}
	if b.indexActive && rCage != nil {
		b.entityIndex.set(rCage.GetEntity().GetId(), b.containerCounter-1)
	}
	return target
}

// dynamicDedupMatch reports whether the bucket already holds a dynamic entry for
// entityId within planeEpsilon of (p0x,p0y,p0z), using the entity index when
// active. It returns the matching entry, or nil when no match exists.
func (b *Bucket) dynamicDedupMatch(entityId uint64, p0x, p0y, p0z float64) *Entry {
	if idx, matched := b.indexDynamicMatch(entityId, p0x, p0y, p0z); matched {
		return b.currPool[idx]
	}
	return nil
}

// replaceCoplanarManifold replaces a coplanar contact when the candidate improves penetration or manifold spread.
func (b *Bucket) replaceCoplanarManifold(coplanar *[aabb.MaxManifoldPoints]int, coplanarCount int, bucket BucketType, lCage *Cage, rFace IFace, dist, penetration, normalX, normalY, normalZ, p0x, p0y, p0z, maxZ float64, iMode ImpactMode) {
	minPenIdx := coplanar[0]
	minPen := b.currPool[minPenIdx].penetration
	for k := 1; k < coplanarCount; k++ {
		idx := coplanar[k]
		if p := b.currPool[idx].penetration; p < minPen {
			minPen = p
			minPenIdx = idx
		}
	}
	if penetration > minPen+1e-4 {
		target := b.currPool[minPenIdx]
		b.rebuildEntry(target, bucket, lCage, nil, rFace, dist, penetration, normalX, normalY, normalZ, p0x, p0y, p0z, maxZ, iMode)
		b.matchWarmStart(target)
		return
	}

	worstSlot := -1
	worstMinDistSq := math.MaxFloat64
	for s := range coplanarCount {
		es := b.currPool[coplanar[s]]
		if es.penetration > penetration+1e-4 {
			continue
		}
		minDSq := math.MaxFloat64
		for k := range coplanarCount {
			if k == s {
				continue
			}
			ek := b.currPool[coplanar[k]]
			dx := es.p0X - ek.p0X
			dy := es.p0Y - ek.p0Y
			dz := es.p0Z - ek.p0Z
			if dSq := dx*dx + dy*dy + dz*dz; dSq < minDSq {
				minDSq = dSq
			}
		}
		if minDSq < worstMinDistSq {
			worstMinDistSq = minDSq
			worstSlot = s
		}
	}
	if worstSlot < 0 {
		return
	}

	candMinDistSq := math.MaxFloat64
	for k := range coplanarCount {
		if k == worstSlot {
			continue
		}
		ek := b.currPool[coplanar[k]]
		dx := p0x - ek.p0X
		dy := p0y - ek.p0Y
		dz := p0z - ek.p0Z
		if dSq := dx*dx + dy*dy + dz*dz; dSq < candMinDistSq {
			candMinDistSq = dSq
		}
	}
	if candMinDistSq > worstMinDistSq*(1.0+1e-3) {
		target := b.currPool[coplanar[worstSlot]]
		b.rebuildEntry(target, bucket, lCage, nil, rFace, dist, penetration, normalX, normalY, normalZ, p0x, p0y, p0z, maxZ, iMode)
		b.matchWarmStart(target)
	}
}

// rebuildKeepingWarm rebuilds entry and preserves or restores warm-start impulses when applicable.
func (b *Bucket) rebuildKeepingWarm(entry *Entry, bucket BucketType, lCage *Cage, rCage *Cage, rFace IFace, dist, penetration, normalX, normalY, normalZ, p0x, p0y, p0z, maxZ float64, iMode ImpactMode) {
	wN, wTx, wTy, wTz := entry.GetWarmImpulse()
	wasWarmEligible := entry.warmEligible
	b.rebuildEntry(entry, bucket, lCage, rCage, rFace, dist, penetration, normalX, normalY, normalZ, p0x, p0y, p0z, maxZ, iMode)
	if iMode == ImpactStep {
		return
	}
	if wN > 0.0 {
		entry.warmEligible = wasWarmEligible
		entry.SetWarmImpulse(wN, wTx, wTy, wTz)
		return
	}
	b.matchWarmStart(entry)
}

// matchWarmStart restores scaled warm impulses from the best matching previous entry, if one is available.
func (b *Bucket) matchWarmStart(entry *Entry) {
	if b.prevCount == 0 || entry.iMode == ImpactStep {
		return
	}
	var targetId uint64
	if entry.rCage != nil {
		targetId = entry.rCage.GetEntity().GetId()
	}

	lCage := entry.lCage
	warmRadius := math.Max(0.5, math.Min(lCage.eRadX, math.Min(lCage.eRadY, lCage.eRadZ))*0.25)
	bestDistSq := warmRadius * warmRadius
	var bestPrev *Entry

	candidates, ok := b.warmCandidates(targetId)
	if !ok {
		return
	}

	for _, i := range candidates {
		w := b.prevPool[i]
		if w.warmConsumed || w.acc.GetNormal() <= 0.0 {
			continue
		}
		nDot := entry.nX*w.nX + entry.nY*w.nY + entry.nZ*w.nZ
		if nDot <= 0.90 {
			continue
		}
		if targetId == 0 && w.rFace != entry.rFace && nDot <= 0.99 {
			continue
		}
		dx := entry.p0X - w.p0X
		dy := entry.p0Y - w.p0Y
		dz := entry.p0Z - w.p0Z
		if distSq := dx*dx + dy*dy + dz*dz; distSq < bestDistSq {
			bestDistSq = distSq
			bestPrev = w
		}
	}

	if bestPrev != nil {
		bestPrev.warmConsumed = true
		// Ignore impulses from bouncing contacts or initial single-frame crash transients;
		// once persistent across consecutive frames without rebound, seed warm-starting from frame 2+.
		if bestPrev.acc.GetRestTarget() > 1e-3 {
			return
		}
		entry.warmEligible = true
		if !bestPrev.warmEligible {
			return
		}
		accNormal, accTx, accTy, accTz := bestPrev.acc.Get()
		entry.SetWarmImpulse(
			accNormal*warmStartFactor,
			accTx*warmStartFactor,
			accTy*warmStartFactor,
			accTz*warmStartFactor,
		)
	}
}

// warmCandidates returns pool indexes of previous entries matching targetId, using a single-entry
// cache keyed on targetId so consecutive same-target lookups avoid rescanning prevPool. It falls
// back to a full scan and populates the cache when the cached entry does not match targetId.
func (b *Bucket) warmCandidates(targetId uint64) ([]int, bool) {
	if b.warmCandidateValid && b.warmCandidateId == targetId {
		return b.warmCandidateList[:b.warmCandidateCount], true
	}
	count := 0
	for i := 0; i < b.prevCount; i++ {
		w := b.prevPool[i]
		if w.warmConsumed || w.acc.GetNormal() <= 0.0 {
			continue
		}
		wId := w.GetWarmTargetId()
		if wId == noEntityId {
			if w.rCage != nil {
				wId = w.rCage.GetEntity().GetId()
			} else {
				wId = 0
			}
			w.SetWarmTargetId(wId)
		}
		if wId != targetId {
			continue
		}
		if count < len(b.warmCandidateList) {
			b.warmCandidateList[count] = i
		}
		count++
	}
	if count > 0 {
		b.warmCandidateId = targetId
		b.warmCandidateCount = min(count, len(b.warmCandidateList))
		b.warmCandidateValid = true
		return b.warmCandidateList[:b.warmCandidateCount], true
	}
	return nil, false
}
