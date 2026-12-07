package collisions

import (
	"math"
	"sync/atomic"

	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

// ImpactMode identifies how a collision impact should be resolved and prioritized.
type ImpactMode int

const (
	// EdgeABActive marks triangle edge v0->v1 as an active convex or boundary collision edge.
	EdgeABActive uint8 = 1 << 0
	// EdgeBCActive marks triangle edge v1->v2 as an active convex or boundary collision edge.
	EdgeBCActive uint8 = 1 << 1
	// EdgeCAActive marks triangle edge v2->v0 as an active convex or boundary collision edge.
	EdgeCAActive uint8 = 1 << 2
	// EdgeAllActive marks all three triangle edges as active collision edges.
	EdgeAllActive uint8 = EdgeABActive | EdgeBCActive | EdgeCAActive
)

// IFace abstracts a world or local collision triangle face with bounds, normal, and edge metadata.
type IFace interface {
	GetAABB() *aabb.AABB

	GetNormal() (float64, float64, float64)

	GetNormalAbs() (float64, float64, float64)

	Translate(int, float64, float64, float64) (float64, float64, float64)

	GetParentSolver() *Solver

	Get0() (float64, float64, float64)

	Get1() (float64, float64, float64)

	Get2() (float64, float64, float64)

	IsSolid() bool

	IsSingleSided() bool

	ActiveEdgeMask() uint8

	GetParent() any
}

const (
	// ImpactInelastic represents a collision mode where objects experience infinite resistance to penetration or displacement.
	ImpactInelastic = ImpactMode(1)
	// ImpactElastic represents a collision impact mode where entities respond elastically, maintaining relative motion post-impact.
	ImpactElastic = ImpactMode(2)
	// ImpactStep is a constant representing a collision mode where the entity encounters a step or small height difference.
	ImpactStep = ImpactMode(3)
)

// Priority returns the collision ordering rank for the impact mode, with unknown modes ranked lowest.
func (iMode ImpactMode) Priority() int {
	switch iMode {
	case ImpactInelastic:
		return 3
	case ImpactElastic:
		return 2
	case ImpactStep:
		return 1
	default:
		return 0
	}
}

// satFilterEpsilon defines the tolerance threshold used in SAT to filter phantom plane projections in collision detection.
const satFilterEpsilon = 0.05

// planeEpsilon is a tolerance value used for floating-point precision when comparing coplanar planes or distances.
const planeEpsilon = 0.01

// toiTieEpsilon represents a small positive threshold used to handle numerical imprecision in time of impact calculations.
const toiTieEpsilon = 1e-4

// totalSlots represents the total available per-frame slots across all collision buckets.
const totalSlots = BucketSize * FacesPerBucket

// floorGroundTolerance keeps floor contact grounded within a small vertical hover band.
const floorGroundTolerance = 0.25

// floorNormalThreshold matches the rigid-body floor normal threshold for valid ground support.
const floorNormalThreshold = 0.7

// localSlotMax caps reusable local-space AABB entities needed during narrow-phase translation.
const localSlotMax = 2

// Cage manages broad-phase swept bounds, narrow-phase contact accumulation, and pushout state for a physical entity.
type Cage struct {
	seen                []uint64
	session             uint64
	id                  uint64
	object              aabb.IObject
	entity              *rigid_body.Entity
	buckets             [BucketSize]*Bucket
	ellipsoid           *rigid_body.Entity
	ellipsoidLocal      [localSlotMax]*rigid_body.Entity
	cX, cY, cZ          float64
	dX, dY, dZ          float64
	tX, tY, tZ          float64
	eRadX, eRadY, eRadZ float64
	volumeObj           aabb.IObject
	distance            float64

	cradle           *Cradle
	maxStep          float64
	faces            []*Faces
	facesIdx         int
	manifold         *aabb.OBBManifold
	staticContact    *StaticFaceContact
	hasFloor         bool
	applied          bool
	appliedX         float64
	appliedY         float64
	appliedZ         float64
	clampX           float64
	clampY           float64
	clampZ           float64
	prevRadX         float64
	prevRadY         float64
	prevRadZ         float64
	prevQX           float64
	prevQY           float64
	prevQZ           float64
	prevQW           float64
	prevKeepUpright  bool
	forceStaticClamp bool

	passDX           float64
	passDY           float64
	passDZ           float64
	stepDX           float64
	stepDY           float64
	stepDZ           float64
	hasSpawnOrigin   bool
	spawnX           float64
	spawnY           float64
	spawnZ           float64
	collisionGroup   uint64
	solver           *Solver
	slots            *Slots
	acquireWave      uint64
	acquiring        bool
	staticSlotStart  int
	staticSlotEnd    int
	pending          *PendingDynamicContacts
	touchPartners    []*Cage
	touchPartnersLen int
}

var _counter atomic.Uint64

// --- Lifecycle & Setup ---

// NewCageSequence creates a new Cage using the next atomic sequence ID.
func NewCageSequence() *Cage {
	id := _counter.Add(1) - 1
	return NewCage(id)
}

// NewCage creates a Cage with identifier id and preallocated collision scratch buffers.
func NewCage(id uint64) *Cage {
	c := &Cage{
		id:               id,
		seen:             make([]uint64, 64),
		solver:           nil,
		ellipsoid:        rigid_body.NewEntity(0, 0, 0, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 0),
		volumeObj:        nil,
		slots:            NewSlots(),
		faces:            make([]*Faces, 8),
		facesIdx:         0,
		hasFloor:         false,
		manifold:         aabb.NewOBBManifold(),
		staticContact:    NewStaticFaceContact(),
		cradle:           NewCradleCache(),
		pending:          NewPendingDynamicContacts(16),
		touchPartners:    make([]*Cage, 4),
		touchPartnersLen: 0,
	}
	for i := 0; i < len(c.faces); i++ {
		c.faces[i] = NewFaces()
	}
	for i := range BucketSize {
		c.buckets[i] = NewBucket(i)
	}
	for i := range len(c.ellipsoidLocal) {
		c.ellipsoidLocal[i] = rigid_body.NewEntity(0, 0, 0, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 0)
	}
	return c
}

// Setup binds solver, its object, and its entity to the collision cage.
func (s *Cage) Setup(solver *Solver) error {
	s.solver = solver
	s.object = s.solver.GetObject()
	s.entity = s.solver.GetEntity()
	return nil
}

// Rebuild recalculates the collision cage dimensions, position, and broad-phase swept volume for session using maxStep.
func (s *Cage) Rebuild(maxStep float64, session uint64) {
	s.session = session
	lEnt := s.entity
	// Calculate Position
	s.stepDX, s.stepDY, s.stepDZ = lEnt.GetFrameDisplacement()
	s.dX, s.dY, s.dZ = s.stepDX, s.stepDY, s.stepDZ

	entCX, entCY, entCZ := lEnt.GetCenter()
	s.cX, s.cY, s.cZ = entCX, entCY, entCZ
	s.eRadX, s.eRadY, s.eRadZ = lEnt.HalfExtents()

	keepUpright := lEnt.KeepUpright()
	qx, qy, qz, qw := lEnt.GetQRotation().Get()
	if keepUpright != s.prevKeepUpright ||
		s.eRadX != s.prevRadX || s.eRadY != s.prevRadY || s.eRadZ != s.prevRadZ ||
		qx != s.prevQX || qy != s.prevQY || qz != s.prevQZ || qw != s.prevQW {
		s.forceStaticClamp = true
		s.prevKeepUpright = keepUpright
		s.prevRadX, s.prevRadY, s.prevRadZ = s.eRadX, s.eRadY, s.eRadZ
		s.prevQX, s.prevQY, s.prevQZ, s.prevQW = qx, qy, qz, qw
	}

	s.tX, s.tY, s.tZ = s.cX+s.stepDX, s.cY+s.stepDY, s.cZ+s.stepDZ
	clampBaseX, clampBaseY, clampBaseZ := entCX, entCY, entCZ
	if s.hasSpawnOrigin {
		s.cX, s.cY, s.cZ = s.spawnX, s.spawnY, s.spawnZ
		s.dX = s.tX - s.cX
		s.dY = s.tY - s.cY
		s.dZ = s.tZ - s.cZ
		clampBaseX, clampBaseY, clampBaseZ = s.spawnX, s.spawnY, s.spawnZ
		s.forceStaticClamp = true
		s.hasSpawnOrigin = false
	}
	s.passDX, s.passDY, s.passDZ = s.dX, s.dY, s.dZ

	sx, sy, sz := s.sweptHalfExtents(lEnt)

	// Calculate absolute extremes (Broad-Phase Linear + Angular Swept Volume)
	minX := s.cX - sx + math.Min(0, s.dX)
	maxX := s.cX + sx + math.Max(0, s.dX)
	minY := s.cY - sy + math.Min(0, s.dY)
	maxY := s.cY + sy + math.Max(0, s.dY)
	minZ := s.cZ - sz + math.Min(0, s.dZ)
	maxZ := s.cZ + sz + math.Max(0, s.dZ)

	// Canonical mapping for Rect/AABB
	s.ellipsoid.Rebuild(minX, minY, minZ, maxX-minX, maxY-minY, maxZ-minZ)

	for i := range len(s.buckets) {
		s.buckets[i].Rebuild()
	}

	s.volumeObj = nil
	s.distance = math.MaxFloat64

	s.slots.Reset()
	s.cradle.Reset()
	s.hasFloor = false
	s.applied = false
	s.acquiring = false
	s.acquireWave = 0
	s.staticSlotStart = 0
	s.staticSlotEnd = 0
	s.pending.Reset()
	s.touchPartnersLen = 0
	s.clampX, s.clampY, s.clampZ = clampBaseX, clampBaseY, clampBaseZ
	s.staticContact.Reset()
	s.maxStep = maxStep
}

// ZeroDisplacement resets any pending displacement delta and frame push baselines on this cage when entering sleep.
func (s *Cage) ZeroDisplacement() {
	s.dX, s.dY, s.dZ = 0, 0, 0
	s.stepDX, s.stepDY, s.stepDZ = 0, 0, 0
	s.passDX, s.passDY, s.passDZ = 0, 0, 0
	s.applied = false
	curX, curY, curZ := s.entity.GetCenter()
	s.cX, s.cY, s.cZ = curX, curY, curZ
	s.tX, s.tY, s.tZ = curX, curY, curZ
	s.appliedX, s.appliedY, s.appliedZ = curX, curY, curZ
}

// SetSpawnOrigin records a safe pre-spawn or pre-rotation origin for the next Rebuild sweep and static clamp.
func (s *Cage) SetSpawnOrigin(x, y, z float64) {
	s.spawnX, s.spawnY, s.spawnZ = x, y, z
	s.hasSpawnOrigin = true
	s.forceStaticClamp = true
}

// HasSpawnOrigin reports whether a pending spawn origin is set on this cage.
func (s *Cage) HasSpawnOrigin() bool {
	return s.hasSpawnOrigin
}

// SetApplied marks the collision cage as having applied its frame displacement and records entity center for tracking push-out offset.
func (s *Cage) SetApplied() {
	s.applied = true
	lEnt := s.entity
	s.appliedX, s.appliedY, s.appliedZ = lEnt.GetCenter()
}

// GetPushOffset returns the accumulated positional push-out offset of the entity in the current frame.
func (s *Cage) GetPushOffset() (float64, float64, float64) {
	lEnt := s.entity
	curX, curY, curZ := lEnt.GetCenter()
	if s.applied {
		return curX - s.appliedX, curY - s.appliedY, curZ - s.appliedZ
	}
	return curX - s.cX, curY - s.cY, curZ - s.cZ
}

// SetCollisionGroup assigns a non-zero skeleton/island collision filter group ID.
func (s *Cage) SetCollisionGroup(group uint64) {
	s.collisionGroup = group
}

// GetCollisionGroup returns this cage's collision filter group ID (0 means default, collides with all).
func (s *Cage) GetCollisionGroup() uint64 {
	return s.collisionGroup
}

// --- Parallel Acquisition & Face Queuing ---

// BeginAcquire switches this cage into read-only parallel acquisition mode for wave.
func (s *Cage) BeginAcquire(wave uint64) {
	s.acquireWave = wave
	s.acquiring = true
	s.staticSlotStart = 0
	s.staticSlotEnd = 0
	s.pending.Reset()
}

// FinalizeAcquireSlots moves any static slots acquired before dynamic merges to the end of s.slots
// so PGS warm-start and resolve sweeps anchor multi-body pushes into static world surfaces cleanly.
func (s *Cage) FinalizeAcquireSlots() {
	if s.staticSlotEnd > s.staticSlotStart && s.staticSlotEnd < s.slots.Len() {
		s.slots.RotateRangeToEnd(s.staticSlotStart, s.staticSlotEnd)
	}
	s.staticSlotStart = 0
	s.staticSlotEnd = 0
}

// EndAcquire leaves parallel acquisition mode for deterministic merge and solve.
func (s *Cage) EndAcquire() {
	s.acquiring = false
}

// IsAcquiring reports whether this cage is in parallel read-only acquisition mode.
func (s *Cage) IsAcquiring() bool {
	return s.acquiring
}

// AddFace appends a pair of faces (rFace and lFace) to the pending face queue, growing storage if needed.
func (s *Cage) AddFace(rFace IFace, lFace IFace) {
	if s.facesIdx >= len(s.faces) {
		n := make([]*Faces, len(s.faces)*2)
		copy(n, s.faces)
		for i := len(s.faces); i < len(n); i++ {
			n[i] = NewFaces()
		}
		s.faces = n
	}
	f := s.faces[s.facesIdx]
	f.rFace.SetIFace(rFace)
	f.lFace.SetIFace(lFace)
	s.facesIdx++
}

// Commit processes pending face overlaps in this Cage against either another dynamic Cage or static world geometry.
func (s *Cage) Commit(rCage *Cage) {
	if rCage != nil {
		if s.acquiring {
			s.dynamicFacesAcquireManifold(rCage)
		} else {
			s.dynamicFacesCommitManifold(rCage)
		}
		s.facesIdx = 0
		return
	}
	if s.acquiring {
		s.staticSlotStart = s.slots.Len()
		s.staticContact.Commit(s, s.ellipsoid.GetAABB())
		s.staticSlotEnd = s.slots.Len()
	} else {
		s.staticContact.Commit(s, s.ellipsoid.GetAABB())
	}
	s.facesIdx = 0
}

// HasSeen checks if the given Cage has already been marked as seen in the current session.
func (s *Cage) HasSeen(rCage *Cage) bool {
	if rCage.id >= uint64(len(s.seen)) {
		return s.session == 0
	}
	return s.seen[rCage.id] == s.session
}

// Seen marks a given Cage as observed by this Cage within the current session.
func (s *Cage) Seen(rCage *Cage) {
	if rCage.id >= uint64(len(s.seen)) {
		s.growSeen(rCage.id)
	}
	s.seen[rCage.id] = s.session
}

// growSeen expands the seen-session tracking slice to accommodate idx while preserving existing marks.
func (s *Cage) growSeen(idx uint64) {
	newCap := uint64(len(s.seen)) * 2
	if newCap <= idx {
		newCap = idx + 64
	}
	n := make([]uint64, newCap)
	copy(n, s.seen)
	s.seen = n
}

// addTouchPartner records partner in s's touch buffer once per step, growing beyond the initial 8-slot backing if needed.
func (s *Cage) addTouchPartner(partner *Cage) {
	for idx := range s.touchPartnersLen {
		if s.touchPartners[idx] == partner {
			return
		}
	}

	if s.touchPartnersLen >= len(s.touchPartners) {
		newLen := len(s.touchPartners) * 2
		n := make([]*Cage, newLen)
		copy(n, s.touchPartners)
		s.touchPartners = n
	}
	s.touchPartners[s.touchPartnersLen] = partner
	s.touchPartnersLen++
}

// TouchPartnersLen returns the number of zero-penetration kinematic floor partners recorded on this cage.
func (s *Cage) TouchPartnersLen() int {
	return s.touchPartnersLen
}

// TouchPartnerAt returns the recorded kinematic touch partner at idx.
func (s *Cage) TouchPartnerAt(idx int) *Cage {
	return s.touchPartners[idx]
}

// --- DynamicFaces ---

// DynamicFacesCanAcquire reports whether this cage owns evaluating the dynamic pair (s, rCage)
// during parallel read-only acquisition without writing to rCage.
func (s *Cage) DynamicFacesCanAcquire(rCage *Cage) bool {
	if s == rCage {
		return false
	}
	if s.acquiring && !rCage.entity.IsSleeping() && rCage.acquireWave == s.acquireWave {
		if s.id > rCage.id || (s.id == rCage.id && s.entity.GetId() > rCage.entity.GetId()) {
			return false
		}
	}
	if s.HasSeen(rCage) {
		return false
	}
	s.Seen(rCage)
	return true
}

// DynamicFacesSortPending deterministically sorts buffered dynamic contacts by partner ID.
func (s *Cage) DynamicFacesSortPending() {
	s.pending.Sort()
}

// DynamicFacesFlushPending merges buffered read-only dynamic contacts symmetrically into buckets and slots.
func (s *Cage) DynamicFacesFlushPending() {
	n := s.pending.Len()
	for i := range n {
		pd := s.pending.At(i)
		rCage := pd.partner
		rSleeping := rCage.entity.IsSleeping()
		if !rSleeping {
			rCage.Seen(s)
			if pd.wasSleeping {
				// Partner transitioned sleeping -> awake in mergeWaveWakes and ran StagePrepare:
				// re-evaluate narrow-phase manifold using its updated post-prepare displacement.
				s.AddFace(pd.rFace, pd.recipFace)
				var refreshed PendingDynamicContact
				ok := s.dynamicFacesBuildPending(rCage, &refreshed)
				s.DynamicFacesDiscardPending()
				if ok {
					s.dynamicFacesApplyPending(&refreshed)
				}
				continue
			}
		}
		s.dynamicFacesApplyPending(pd)
	}
	s.pending.Reset()
}

// DynamicFacesDiscardPending clears queued faces without committing them when a speculative query does not hit.
func (s *Cage) DynamicFacesDiscardPending() {
	s.facesIdx = 0
}

// DynamicFacesWillHit reports whether the queued solid faces against rCage produce a real narrow-phase hit,
// or an upright dynamic actor is resting flush on top of a kinematic body.
func (s *Cage) DynamicFacesWillHit(rCage *Cage) bool {
	if _, _, ok := s.dynamicFacesFirstSolid(); !ok {
		return false
	}
	s.dynamicFacesEvalManifold(rCage)
	m := s.manifold
	if m.GetHit() && m.GetPenetration() > 0 && m.GetCount() > 0 {
		return true
	}
	if s.entity.KeepUpright() && rCage.entity.IsKinematic() {
		_, _, nz := m.GetNormal()
		if nz >= floorNormalThreshold && m.GetGap() <= floorGroundTolerance {
			rEnt := rCage.entity
			rCx, rCy, _ := rEnt.GetCenter()
			rDx, rDy, _ := rEnt.GetFrameDisplacement()
			rTx, rTy := rCx+rDx, rCy+rDy
			rRadX, rRadY, _ := rEnt.HalfExtents()
			return s.overlapsTargetXY(rTx-rRadX, rTx+rRadX, rTy-rRadY, rTy+rRadY)
		}
	}
	return false
}

// DynamicFacesShouldWake reports whether the latest DynamicFacesWillHit manifold warrants waking sleeping rCage.
// Calm resting contacts against a grounded sleeping floor partner avoid triggering pile-wide wake cascades.
func (s *Cage) DynamicFacesShouldWake(rCage *Cage) bool {
	lEnt := s.entity
	rEnt := rCage.GetEntity()
	if lEnt.KeepUpright() || !rEnt.IsOnGround() {
		return true
	}
	m := s.manifold
	_, _, nz := m.GetNormal()
	if nz < -0.30 && lEnt.HasSupportMotion(0.0, true) {
		return true
	}
	if lEnt.HasWakeMotion(0.0, true) {
		return true
	}
	penThresh := 0.05
	if nz > 0.30 {
		penThresh = lEnt.FloorWakePenThreshold()
	}
	maxPtPen := 0.0
	cnt := m.GetCount()
	for pi := range cnt {
		if _, _, _, ptPen := m.GetPoint(pi); ptPen > maxPtPen {
			maxPtPen = ptPen
		}
	}
	return maxPtPen > penThresh && nz > -0.70
}

// dynamicFacesFirstSolid returns the first dynamic face pair queued on the cage where either face is solid.
func (s *Cage) dynamicFacesFirstSolid() (IFace, IFace, bool) {
	for i := 0; i < s.facesIdx; i++ {
		f := s.faces[i]
		if f.rFace.IsSolid() || f.lFace.IsSolid() {
			return f.rFace.IFace, f.lFace.IFace, true
		}
	}
	return nil, nil, false
}

// dynamicFacesEvalManifold populates s.manifold for a dynamic pair and returns the partner's target geometry.
func (s *Cage) dynamicFacesEvalManifold(rCage *Cage) (lUpright, rUpright bool, rTx, rTy, rTz, rDX, rDY, rDZ, rRadX, rRadY, rRadZ float64) {
	lEnt := s.entity
	rEnt := rCage.GetEntity()
	lUpright = lEnt.KeepUpright()
	rUpright = rEnt.KeepUpright()
	s.eRadX, s.eRadY, s.eRadZ = lEnt.HalfExtents()

	rEntDX, rEntDY, rEntDZ := rEnt.GetFrameDisplacement()
	rCX, rCY, rCZ := rEnt.GetCenter()
	rDX, rDY, rDZ = rEntDX, rEntDY, rEntDZ
	if rCage.session == s.session {
		rCX, rCY, rCZ = rCage.cX, rCage.cY, rCage.cZ
		rDX, rDY, rDZ = rCage.dX, rCage.dY, rCage.dZ
	}
	rTx, rTy, rTz = rCX+rDX, rCY+rDY, rCZ+rDZ
	rRadX, rRadY, rRadZ = rEnt.HalfExtents()

	m := s.manifold
	switch {
	case lUpright && rUpright:
		m.ComputeCylinderSweptAtOffset(
			s.cX, s.cY, s.cZ, s.dX, s.dY, s.dZ, s.eRadX, s.eRadZ,
			rCX, rCY, rCZ, rDX, rDY, rDZ, rRadX, rRadZ,
		)
	case lUpright:
		m.ComputeCylinderOBBSweptAtOffset(
			s.cX, s.cY, s.cZ, s.dX, s.dY, s.dZ, s.eRadX, s.eRadZ,
			rEnt.BoundingBox, rEntDX, rEntDY, rEntDZ,
		)
	case rUpright:
		m.ComputeOBBCylinderSweptAtOffset(
			lEnt.BoundingBox, s.dX, s.dY, s.dZ,
			rCX, rCY, rCZ, rDX, rDY, rDZ, rRadX, rRadZ,
		)
	default:
		m.ComputeSweptAtOffset(lEnt.BoundingBox, rEnt.BoundingBox, s.dX, s.dY, s.dZ, rEntDX, rEntDY, rEntDZ)
	}
	return lUpright, rUpright, rTx, rTy, rTz, rDX, rDY, rDZ, rRadX, rRadY, rRadZ
}

// dynamicFacesAcquireManifold evaluates a dynamic collision pair into s.pending without mutating rCage.
func (s *Cage) dynamicFacesAcquireManifold(rCage *Cage) {
	out := s.pending.Current()
	if s.dynamicFacesBuildPending(rCage, out) {
		s.pending.Next()
	}
}

// dynamicFacesCommitManifold resolves an overlapping or swept-colliding dynamic pair using upright cylinder
// geometry when KeepUpright is active and 15-axis OBB SAT + conservative advancement otherwise.
func (s *Cage) dynamicFacesCommitManifold(rCage *Cage) {
	var pd PendingDynamicContact
	if s.dynamicFacesBuildPending(rCage, &pd) {
		s.dynamicFacesApplyPending(&pd)
	}
}

// dynamicFacesBuildPending populates out with read-only narrow-phase dynamic pair results without mutating rCage.
func (s *Cage) dynamicFacesBuildPending(rCage *Cage, out *PendingDynamicContact) bool {
	rFace, recipFace, ok := s.dynamicFacesFirstSolid()
	if !ok {
		return false
	}

	lEnt := s.entity
	rEnt := rCage.GetEntity()
	lUpright, rUpright, rTx, rTy, rTz, _, _, rDZ, rRadX, rRadY, rRadZ := s.dynamicFacesEvalManifold(rCage)

	rSleep := rEnt.IsSleeping()
	m := s.manifold
	mNormalX, mNormalY, mNormalZ := m.GetNormal()
	b := Normal2BucketType(mNormalX, mNormalY, mNormalZ)
	if !m.GetHit() {
		xyOverlap := s.overlapsTargetXY(rTx-rRadX, rTx+rRadX, rTy-rRadY, rTy+rRadY)
		if lUpright && rUpright {
			sumR := s.eRadX + rRadX
			dx, dy := s.tX-rTx, s.tY-rTy
			xyOverlap = dx*dx+dy*dy < sumR*sumR
		}
		gap := m.GetGap()
		var selfFloor, partnerFloor bool
		if gap <= floorGroundTolerance && xyOverlap {
			if b == BucketFloor && mNormalZ >= floorNormalThreshold {
				selfFloor = lUpright || lEnt.HasDynamicRestFloorGap(s.dZ, gap, rDZ)
			} else if b == BucketCeiling && mNormalZ <= -floorNormalThreshold {
				partnerFloor = rUpright || rEnt.HasDynamicRestFloorGap(rDZ, gap, s.dZ)
			}
		}
		if !selfFloor && !partnerFloor {
			return false
		}
		out.partner = rCage
		out.rFace = rFace
		out.recipFace = recipFace
		out.selfFloor = selfFloor
		out.partnerFloor = partnerFloor
		out.wasSleeping = rSleep
		out.hit = false
		out.pointCount = -1
		return true
	}

	penetration := m.GetPenetration()
	count := m.GetCount()
	dist := -penetration
	selfFloor := b == BucketFloor && mNormalZ >= floorNormalThreshold && dist <= floorGroundTolerance
	partnerFloor := b == BucketCeiling && mNormalZ <= -floorNormalThreshold && dist <= floorGroundTolerance

	if penetration <= 0 || count == 0 {
		if !selfFloor && !partnerFloor {
			return false
		}
		out.partner = rCage
		out.rFace = rFace
		out.recipFace = recipFace
		out.selfFloor = selfFloor
		out.partnerFloor = partnerFloor
		out.wasSleeping = rSleep
		out.hit = false
		out.pointCount = 0
		return true
	}

	out.partner = rCage
	out.rFace = rFace
	out.recipFace = recipFace
	out.normalX = mNormalX
	out.normalY = mNormalY
	out.normalZ = mNormalZ
	out.penetration = penetration
	out.rMaxZ = rTz + rRadZ
	out.selfFloor = selfFloor
	out.partnerFloor = partnerFloor
	out.wasSleeping = rSleep
	out.hit = true
	out.pointCount = count
	for pi := range count {
		out.points[pi][0], out.points[pi][1], out.points[pi][2], out.points[pi][3] = m.GetPoint(pi)
	}
	return true
}

// dynamicFacesResolveWallMode computes wall/step resolution mode and sub-floor skip flags for one side of a dynamic pair.
func (s *Cage) dynamicFacesResolveWallMode(b BucketType, ent *rigid_body.Entity, otherMaxZ float64, sleep bool) (mode ImpactMode, skip bool, subFloorSkip bool) {
	if sleep {
		return ImpactElastic, true, false
	}
	mode = ImpactElastic
	if b.IsWall() && (ent.KeepUpright() || s.maxStep > 0) {
		baseZ := s.GetBaseZ()
		minBaseZ := math.Min(baseZ, baseZ+s.dZ)
		if otherMaxZ <= minBaseZ+satFilterEpsilon {
			return mode, true, true
		}
		stepZ := baseZ + s.maxStep
		if s.maxStep > 0 && otherMaxZ <= stepZ {
			mode = ImpactStep
		}
	}
	return mode, false, false
}

// dynamicFacesApplyPending commits a previously captured dynamic contact pair into both cages' buckets and slots.
func (s *Cage) dynamicFacesApplyPending(pd *PendingDynamicContact) {
	rCage := pd.partner
	lEnt := s.entity
	rEnt := rCage.GetEntity()
	lSleep := lEnt.IsSleeping()
	rSleep := rEnt.IsSleeping()

	restGap := !pd.hit && pd.pointCount < 0
	if pd.selfFloor && (restGap || !lSleep) {
		s.hasFloor = true
		if !lSleep && rEnt.IsKinematic() {
			s.addTouchPartner(rCage)
			if !rSleep {
				rCage.addTouchPartner(s)
			}
		}
	}
	if pd.partnerFloor && (restGap || !rSleep) {
		rCage.hasFloor = true
		if !rSleep && lEnt.IsKinematic() {
			rCage.addTouchPartner(s)
			if !lSleep {
				s.addTouchPartner(rCage)
			}
		}
	}
	if !pd.hit {
		return
	}

	b := Normal2BucketType(pd.normalX, pd.normalY, pd.normalZ)
	oppB := b.Opposite()
	rMaxZ := pd.rMaxZ
	lMaxZ := s.tZ + s.eRadZ

	lMode, lSkip, lSubFloor := s.dynamicFacesResolveWallMode(b, lEnt, rMaxZ, lSleep)
	rMode, rSkip, rSubFloor := rCage.dynamicFacesResolveWallMode(oppB, rEnt, lMaxZ, rSleep)
	if lMode == ImpactStep || lSubFloor {
		rSkip = true
	}
	if rMode == ImpactStep || rSubFloor {
		lSkip = true
	}

	if !lSkip || !rSkip {
		for pi := 0; pi < pd.pointCount; pi++ {
			pt := &pd.points[pi]
			ptPen := pt[3]
			if ptPen <= 0 {
				continue
			}
			ptX, ptY, ptZ := pt[0], pt[1], pt[2]
			ptDist := -ptPen
			if !lSkip {
				s.addToBucket(b, rCage, pd.rFace, ptDist, ptPen, pd.normalX, pd.normalY, pd.normalZ, ptX, ptY, ptZ, rMaxZ, lMode)
			}
			if !rSkip {
				rCage.addToBucket(oppB, s, pd.recipFace, ptDist, ptPen, -pd.normalX, -pd.normalY, -pd.normalZ, ptX, ptY, ptZ, lMaxZ, rMode)
				if oppB == BucketFloor {
					rCage.hasFloor = true
				}
			}
		}
	}

	switch b {
	case BucketFloor:
		if !lSleep {
			s.hasFloor = true
		}
	case BucketCeiling:
		if !rSleep {
			rCage.hasFloor = true
		}
	}
}

// --- StaticFaces ---

// StaticFacesNeedsClamp reports whether the entity center moved or KeepUpright toggled since the last validated static clamp.
func (s *Cage) StaticFacesNeedsClamp() bool {
	if s.forceStaticClamp || s.entity.KeepUpright() != s.prevKeepUpright {
		return true
	}
	curX, curY, curZ := s.entity.GetCenter()
	dx := curX - s.clampX
	dy := curY - s.clampY
	dz := curZ - s.clampZ
	const clampToleranceSq = 1e-6
	return dx*dx+dy*dy+dz*dz > clampToleranceSq
}

// StaticFacesCommitClamp records the current entity center and KeepUpright state as the latest statically clamped baseline.
func (s *Cage) StaticFacesCommitClamp() {
	s.clampX, s.clampY, s.clampZ = s.entity.GetCenter()
	s.prevKeepUpright = s.entity.KeepUpright()
	s.forceStaticClamp = false
}

// StaticFacesGetClampState returns the current static clamp baseline coordinates and floor flag.
func (s *Cage) StaticFacesGetClampState() (float64, float64, float64, bool) {
	return s.clampX, s.clampY, s.clampZ, s.hasFloor
}

// StaticFacesRestoreClampState restores the static clamp baseline coordinates and floor flag.
func (s *Cage) StaticFacesRestoreClampState(cx, cy, cz float64, hasFloor bool) {
	s.clampX, s.clampY, s.clampZ = cx, cy, cz
	s.hasFloor = hasFloor
}

// StaticFacesBeginClamp prepares a temporary swept broad-phase cage from the last valid clamped center to the current entity center,
// returning saved frame center, displacement, and target values for restoration in StaticFacesClampEnd.
func (s *Cage) StaticFacesBeginClamp() (origCX, origCY, origCZ, origDX, origDY, origDZ, origTX, origTY, origTZ float64, lAABB *aabb.AABB) {
	origCX, origCY, origCZ = s.cX, s.cY, s.cZ
	origDX, origDY, origDZ = s.dX, s.dY, s.dZ
	origTX, origTY, origTZ = s.tX, s.tY, s.tZ
	ent := s.entity
	s.eRadX, s.eRadY, s.eRadZ = ent.HalfExtents()
	curX, curY, curZ := ent.GetCenter()
	s.cX, s.cY, s.cZ = s.clampX, s.clampY, s.clampZ
	s.tX, s.tY, s.tZ = curX, curY, curZ
	s.dX, s.dY, s.dZ = s.tX-s.cX, s.tY-s.cY, s.tZ-s.cZ
	s.passDX, s.passDY, s.passDZ = s.dX, s.dY, s.dZ
	sx, sy, sz := s.sweptHalfExtents(ent)
	minX := s.cX - sx + math.Min(0.0, s.dX)
	maxX := s.cX + sx + math.Max(0.0, s.dX)
	minY := s.cY - sy + math.Min(0.0, s.dY)
	maxY := s.cY + sy + math.Max(0.0, s.dY)
	minZ := s.cZ - sz + math.Min(0.0, s.dZ)
	maxZ := s.cZ + sz + math.Max(0.0, s.dZ)
	s.ellipsoid.Rebuild(minX, minY, minZ, maxX-minX, maxY-minY, maxZ-minZ)
	s.staticContact.ResetFlatWalls()
	s.staticContact.ResetClampCorners()
	return origCX, origCY, origCZ, origDX, origDY, origDZ, origTX, origTY, origTZ, s.ellipsoid.GetAABB()
}

// StaticFacesClampEnd restores the pre-clamp cage center, displacement, and target fields after post-push static clamping.
func (s *Cage) StaticFacesClampEnd(origCX, origCY, origCZ, origDX, origDY, origDZ, origTX, origTY, origTZ float64) {
	s.cX, s.cY, s.cZ = origCX, origCY, origCZ
	s.dX, s.dY, s.dZ = origDX, origDY, origDZ
	s.passDX, s.passDY, s.passDZ = origDX, origDY, origDZ
	s.tX, s.tY, s.tZ = origTX, origTY, origTZ
}

// StaticFacesAdvanceClampTarget shifts the cage's current sweep target after an external static clamp pushout.
func (s *Cage) StaticFacesAdvanceClampTarget(dx, dy, dz float64) {
	s.tX += dx
	s.tY += dy
	s.tZ += dz
	s.dX = s.tX - s.cX
	s.dY = s.tY - s.cY
	s.dZ = s.tZ - s.cZ
}

// StaticFacesEvalClamp evaluates static contact geometry against lAABB and rFace without mutating Entity or Cinematic.
func (s *Cage) StaticFacesEvalClamp(lAABB *aabb.AABB, rFace IFace) (nx, ny, nz, pen float64, floorHit, apply bool) {
	if !rFace.IsSolid() {
		return 0, 0, 0, 0, false, false
	}
	evalFace := s.staticContact.evalFace
	evalFace.SetIFace(rFace)
	return s.staticFacesEvalClampFace(lAABB, evalFace)
}

// staticFacesEvalClampFace evaluates a solid face against the local AABB, updates geometric contact buffers,
// and returns the contact normal, penetration, floor contact flag, and whether pushout is required.
func (s *Cage) staticFacesEvalClampFace(lAABB *aabb.AABB, rFace *Face) (nx, ny, nz, pen float64, floorHit, apply bool) {
	if !rFace.IsSolid() {
		return 0, 0, 0, 0, false, false
	}
	fc := s.staticContact
	if !s.staticFacesEval(fc, lAABB, rFace) {
		return 0, 0, 0, 0, false, false
	}
	if fc.pen <= 0.0 {
		if fc.bucket == BucketFloor && fc.dist <= floorGroundTolerance {
			s.hasFloor = true
			return 0, 0, 0, 0, true, false
		}
		return 0, 0, 0, 0, false, false
	}
	if fc.bucket == BucketFloor {
		s.hasFloor = true
		floorHit = true
	}
	if fc.bucket.IsWall() {
		if fc.clampWallShouldSkip(s.GetCurrBaseZ(), s.GetBaseZ(), s.maxStep, s.dZ) {
			return 0, 0, 0, 0, floorHit, false
		}
		if fc.cornerHit {
			if fc.HasCoplanarFlatWall() || fc.AddClampCorner(rFace.IFace) {
				return 0, 0, 0, 0, floorHit, false
			}
		} else {
			fc.RecordFlatWall()
		}
	}
	fc.AddClampNormal(fc.nX, fc.nY, fc.nZ)
	return fc.nX, fc.nY, fc.nZ, fc.pen, floorHit, true
}

// StaticFacesCachedLen returns the number of solid faces buffered in the per-frame broadphase cache.
func (s *Cage) StaticFacesCachedLen() int {
	return s.staticContact.cachedFacesLen
}

// StaticFacesEvalCachedAt evaluates the cached static face at idx against lAABB for static clamping.
func (s *Cage) StaticFacesEvalCachedAt(idx int, lAABB *aabb.AABB) (nx, ny, nz, pen float64, floorHit, apply bool) {
	return s.staticFacesEvalClampFace(lAABB, s.staticContact.cachedFaces[idx])
}

// StaticFacesClampCornersLen returns the number of deferred corner faces queued for flush clamping.
func (s *Cage) StaticFacesClampCornersLen() int {
	return s.staticContact.clampCornersLen
}

// StaticFacesEvalFlushClampCornerAt evaluates the deferred clamp corner at idx against lAABB without mutating Entity or Cinematic.
func (s *Cage) StaticFacesEvalFlushClampCornerAt(idx int, lAABB *aabb.AABB) (nx, ny, nz, pen float64, apply bool) {
	fc := s.staticContact
	if !s.staticFacesEval(fc, lAABB, fc.clampCorners[idx]) || fc.pen <= 0.0 {
		return 0, 0, 0, 0, false
	}
	if fc.bucket.IsWall() {
		if fc.clampWallShouldSkip(s.GetCurrBaseZ(), s.GetBaseZ(), s.maxStep, s.dZ) || fc.HasCoplanarFlatWall() {
			return 0, 0, 0, 0, false
		}
	}
	fc.AddClampNormal(fc.nX, fc.nY, fc.nZ)
	return fc.nX, fc.nY, fc.nZ, fc.pen, true
}

// StaticFacesClearFlushClampCorners clears the deferred clamp corner queue after a flush clamp sweep.
func (s *Cage) StaticFacesClearFlushClampCorners() {
	s.staticContact.clampCornersLen = 0
}

// StaticFacesBeginCache initializes the per-frame cached static face list for the given broadphase AABB.
func (s *Cage) StaticFacesBeginCache(lAABB *aabb.AABB) {
	s.staticContact.BeginStaticFaceCache(lAABB)
}

// StaticFacesAddCached records a solid static face in this cage's per-frame broadphase cache.
func (s *Cage) StaticFacesAddCached(rFace IFace) {
	s.staticContact.AddCachedFace(rFace)
}

// StaticFacesCommitCache marks the cage's per-frame cached static faces as complete for reuse.
func (s *Cage) StaticFacesCommitCache() {
	s.staticContact.CommitStaticFaceCache()
}

// StaticFacesBeginPaddedQuery expands lAABB temporarily to cover nearby post-push clamping and starts the static face cache.
func (s *Cage) StaticFacesBeginPaddedQuery(lAABB *aabb.AABB) (minX, minY, minZ, maxX, maxY, maxZ float64) {
	minX, minY, minZ, maxX, maxY, maxZ = lAABB.GetMinMax()
	padX := math.Max(s.eRadX, 4.0) + math.Abs(s.dX)
	padY := math.Max(s.eRadY, 4.0) + math.Abs(s.dY)
	padZ := math.Max(s.maxStep, math.Max(s.eRadZ, 4.0)) + math.Abs(s.dZ)
	lAABB.Rebuild(minX-padX, minY-padY, minZ-padZ, maxX+padX, maxY+padY, maxZ+padZ)
	s.StaticFacesBeginCache(lAABB)
	return minX, minY, minZ, maxX, maxY, maxZ
}

// StaticFacesEndPaddedQuery restores the tight clamp AABB bounds and commits the cached static faces for reuse.
func (s *Cage) StaticFacesEndPaddedQuery(lAABB *aabb.AABB, minX, minY, minZ, maxX, maxY, maxZ float64) {
	lAABB.Rebuild(minX, minY, minZ, maxX, maxY, maxZ)
	s.StaticFacesCommitCache()
}

// StaticFacesHasCache reports whether cached static faces cover lAABB without needing a fresh BVH query.
func (s *Cage) StaticFacesHasCache(lAABB *aabb.AABB) bool {
	return s.staticContact.HasStaticFaceCache(lAABB)
}

// StaticFacesCachePending copies pending static faces queued via AddFace into the per-frame broadphase cache.
func (s *Cage) StaticFacesCachePending(lAABB *aabb.AABB) {
	fc := s.staticContact
	fc.BeginStaticFaceCache(lAABB)
	for i := 0; i < s.facesIdx; i++ {
		fc.AddCachedFace(s.faces[i].rFace.IFace)
	}
	fc.CommitStaticFaceCache()
}

// staticFacesEval evaluates a static world triangle against the cage sweep (bucket, plane normal,
// signed separation distance, anti-phantom-plane filtered penetration, and world face bounds) into out
// without heap allocation or large value copies in the hot path.
func (s *Cage) staticFacesEval(out *StaticFaceContact, lAABB *aabb.AABB, rFace *Face) bool {
	nX, nY, nZ := rFace.GetNormal()
	nAbsX, nAbsY, nAbsZ := rFace.GetNormalAbs()
	if nAbsX == 0 && nAbsY == 0 && nAbsZ == 0 {
		return false
	}

	solidWE := nAbsX > nAbsY && nAbsX > nAbsZ
	solidNS := nAbsY > nAbsZ

	p0x, p0y, p0z := rFace.Get0()
	distStart := (s.cX-p0x)*nX + (s.cY-p0y)*nY + (s.cZ-p0z)*nZ
	rayEff := EffectiveRadius(s.entity, s.eRadX, s.eRadY, s.eRadZ, nX, nY, nZ)

	flipped := false
	var bucket BucketType
	if solidWE || solidNS {
		if distStart < -satFilterEpsilon {
			if rFace.IsSingleSided() {
				if distStart < -rayEff {
					return false
				}
				if !s.entity.KeepUpright() {
					impDotOrig := s.passDX*nX + s.passDY*nY + s.passDZ*nZ
					distT := (s.tX-p0x)*nX + (s.tY-p0y)*nY + (s.tZ-p0z)*nZ
					if distStart <= -0.5*rayEff || impDotOrig >= -satFilterEpsilon || !rFace.IntersectsFiniteTriangle3D(s.eRadX, s.eRadY, s.eRadZ, s.cX, s.cY, s.cZ, s.dX, s.dY, s.dZ, s.tX, s.tY, s.tZ, distStart, distT, false) {
						return false
					}
				}
			} else {
				impDotOrig := s.passDX*nX + s.passDY*nY + s.passDZ*nZ
				if distStart <= -0.5*rayEff || impDotOrig > satFilterEpsilon {
					nX, nY, nZ = -nX, -nY, -nZ
					distStart = -distStart
					flipped = true
				} else if !s.entity.KeepUpright() {
					distT := (s.tX-p0x)*nX + (s.tY-p0y)*nY + (s.tZ-p0z)*nZ
					if impDotOrig >= -satFilterEpsilon || !rFace.IntersectsFiniteTriangle3D(s.eRadX, s.eRadY, s.eRadZ, s.cX, s.cY, s.cZ, s.dX, s.dY, s.dZ, s.tX, s.tY, s.tZ, distStart, distT, false) {
						return false
					}
				}
			}
		}
		if solidWE {
			if nX < 0 {
				bucket = BucketWallWest
			} else {
				bucket = BucketWallEast
			}
		} else {
			if nY < 0 {
				bucket = BucketWallNorth
			} else {
				bucket = BucketWallSouth
			}
		}
	} else {
		rFaceAABB := rFace.GetAABB()
		planeZ := p0z
		if nAbsZ > 1e-5 {
			planeZ = p0z - (nX*(s.cX-p0x)+nY*(s.cY-p0y))/nZ
		}
		isFloor := s.cZ >= planeZ
		if rFaceAABB.GetMaxZ() <= s.cZ {
			isFloor = true
		} else if rFaceAABB.GetMinZ() >= s.cZ {
			isFloor = false
		}
		if isFloor {
			bucket = BucketFloor
			if nZ < 0 {
				nX, nY, nZ = -nX, -nY, -nZ
				distStart = -distStart
			}
		} else {
			bucket = BucketCeiling
			if nZ > 0 {
				nX, nY, nZ = -nX, -nY, -nZ
				distStart = -distStart
			}
		}
	}

	distTarget := (s.tX-p0x)*nX + (s.tY-p0y)*nY + (s.tZ-p0z)*nZ
	dist := distTarget - rayEff
	penetration := rayEff - distTarget

	rFaceAABB := rFace.GetAABB()
	rMinX := rFaceAABB.GetMinX()
	rMaxX := rFaceAABB.GetMaxX()
	rMinY := rFaceAABB.GetMinY()
	rMaxY := rFaceAABB.GetMaxY()
	rMinZ := rFaceAABB.GetMinZ()
	rMaxZ := rFaceAABB.GetMaxZ()

	oX := math.Max(0.0, math.Min(lAABB.GetMaxX()-rMinX, rMaxX-lAABB.GetMinX()))
	oY := math.Max(0.0, math.Min(lAABB.GetMaxY()-rMinY, rMaxY-lAABB.GetMinY()))
	if oX <= 0 || oY <= 0 {
		return false
	}

	out.bucket = bucket
	out.dist = dist
	out.nX, out.nY, out.nZ = nX, nY, nZ
	out.anchorX, out.anchorY, out.anchorZ = p0x, p0y, p0z
	out.origNX, out.origNY, out.origNZ = nX, nY, nZ
	out.origAX, out.origAY, out.origAZ = p0x, p0y, p0z
	out.minX, out.maxX = rMinX, rMaxX
	out.minY, out.maxY = rMinY, rMaxY
	out.minZ, out.maxZ = rMinZ, rMaxZ
	out.cornerHit = false
	out.hasContact = false
	out.wallTopLip = false

	if penetration <= 0 {
		if bucket == BucketFloor && dist <= floorGroundTolerance {
			tBaseZ := s.tZ - rayEff
			if nZ < floorNormalThreshold ||
				!s.overlapsTargetXY(rMinX, rMaxX, rMinY, rMaxY) ||
				rMaxZ < tBaseZ-floorGroundTolerance-satFilterEpsilon ||
				rMinZ > s.tZ+satFilterEpsilon {
				return false
			}
		}
		out.pen = 0
		return true
	}

	oZ := math.Max(0.0, math.Min(lAABB.GetMaxZ()-rMinZ, rMaxZ-lAABB.GetMinZ()))
	if oZ <= 0 {
		return false
	}

	if s.entity.KeepUpright() {
		valid, adjusted, cornerHit, cxN, cyN, czN, cPen, qxW, qyW, qzW, hasPt := rFace.EvalKeepUprightFace(s.entity, bucket, solidWE, solidNS, s.maxStep, s.eRadX, s.eRadY, s.eRadZ, s.cX, s.cY, s.cZ, s.dX, s.dY, s.dZ, s.tX, s.tY, s.tZ, nX, nY, nZ, distStart, distTarget, penetration)
		if !valid || ((solidWE || solidNS) && !cornerHit && !flipped && distStart < -satFilterEpsilon) {
			return false
		}
		if hasPt {
			out.contactX, out.contactY, out.contactZ = qxW, qyW, qzW
			out.hasContact = true
		}
		if adjusted {
			nX, nY, nZ = cxN, cyN, czN
			nAbsX, nAbsY, nAbsZ = math.Abs(nX), math.Abs(nY), math.Abs(nZ)
			solidWE = nAbsX > nAbsY && nAbsX > nAbsZ
			solidNS = !solidWE && nAbsY > nAbsZ
			bucket = Normal2BucketType(nX, nY, nZ)
			rayEff = EffectiveRadius(s.entity, s.eRadX, s.eRadY, s.eRadZ, nX, nY, nZ)
			penetration = cPen
			dist = -cPen
			distTarget = rayEff - cPen
			distStart = distTarget - (s.dX*nX + s.dY*nY + s.dZ*nZ)
			out.bucket = bucket
			out.dist = dist
			out.nX, out.nY, out.nZ = nX, nY, nZ
			out.anchorX, out.anchorY, out.anchorZ = qxW, qyW, qzW
			out.cornerHit = cornerHit
		}
	}

	// Compute TOI (Time Of Impact) between the ellipsoid sweep and the static face.
	rCx := (rMinX + rMaxX) * 0.5
	rCy := (rMinY + rMaxY) * 0.5
	rCz := (rMinZ + rMaxZ) * 0.5
	rRadX := (rMaxX - rMinX) * 0.5
	rRadY := (rMaxY - rMinY) * 0.5
	rRadZ := (rMaxZ - rMinZ) * 0.5

	tEnter, tExit, _, _, _, ok := ComputeTOI(s.cX-rCx, s.cY-rCy, s.cZ-rCz, s.eRadX+rRadX, s.eRadY+rRadY, s.eRadZ+rRadZ, s.dX, s.dY, s.dZ)
	if !ok {
		return false
	}

	impDot := s.dX*nX + s.dY*nY + s.dZ*nZ
	tPlaneEnter, tPlaneExit, okPlane := SweptAxisInterval(distStart, rayEff, impDot)
	if !okPlane {
		return false
	}

	overlapStart := math.Max(tEnter, tPlaneEnter)
	overlapEnd := math.Min(math.Min(1.0, tExit), tPlaneExit)
	if overlapStart > overlapEnd+toiTieEpsilon || overlapEnd < -toiTieEpsilon || overlapStart > 1.0+toiTieEpsilon {
		return false
	}

	// Separate pre-existing penetration at t = 0 (pen0) from penetration added by frame motion (deltaPen).
	// A plane is treated as phantom if projected penetration exceeds physical AABB overlap along its dominant axis.
	pen0 := math.Max(0.0, rayEff-distStart)
	deltaPen := math.Max(0.0, penetration-pen0)

	const multiAxisThreshold = 0.05
	normOX := oX
	if nAbsX > 1e-5 && nAbsX < 1.0 {
		normOX = oX / nAbsX
	}
	normOY := oY
	if nAbsY > 1e-5 && nAbsY < 1.0 {
		normOY = oY / nAbsY
	}
	normOZ := oZ
	if nAbsZ > 1e-5 && nAbsZ < 1.0 {
		normOZ = oZ / nAbsZ
	}
	var axisOverlap float64
	if solidWE {
		axisOverlap = normOX
	} else if solidNS {
		axisOverlap = normOY
	} else {
		axisOverlap = normOZ
	}
	if distTarget >= 0.0 {
		activeAxes := 0
		if nAbsX > multiAxisThreshold {
			activeAxes++
		}
		if nAbsY > multiAxisThreshold {
			activeAxes++
		}
		if nAbsZ > multiAxisThreshold {
			activeAxes++
		}
		if activeAxes > 1 {
			if nAbsX > multiAxisThreshold && normOX < axisOverlap {
				axisOverlap = normOX
			}
			if nAbsY > multiAxisThreshold && normOY < axisOverlap {
				axisOverlap = normOY
			}
			if nAbsZ > multiAxisThreshold && normOZ < axisOverlap {
				axisOverlap = normOZ
			}
		}
	}
	// Cap steep upward spike-tip pushout by vertical clearance only when an upward spike tip pokes beneath the body top.
	if (solidWE || solidNS) && nZ >= 0.6 && (s.tZ-s.eRadZ) > rMinZ && rMaxZ < s.tZ+s.eRadZ {
		if oz := oZ / nZ; oz < axisOverlap {
			axisOverlap = oz
		}
	}
	minOverlap := axisOverlap + deltaPen

	if !s.entity.KeepUpright() {
		if !rFace.IntersectsFiniteTriangleOBB(s.entity, s.cX, s.cY, s.cZ, s.dX, s.dY, s.dZ, s.tX, s.tY, s.tZ, distStart, distTarget) {
			return false
		}
		if distTarget >= -satFilterEpsilon {
			if clipPen, clipMinZ, hasClip := out.ComputePrismPenetration(s, rFace, s.tX, s.tY, s.tZ, nX, nY, nZ); hasClip {
				if bucket.IsWall() && rMaxZ-clipMinZ <= floorGroundTolerance {
					effPreMinZ := clipMinZ - s.dZ
					if _, preMinZ, preHas := out.ComputePrismPenetration(s, rFace, s.cX, s.cY, s.cZ, nX, nY, nZ); preHas {
						effPreMinZ = preMinZ
					}
					if (rMaxZ <= clipMinZ+satFilterEpsilon && effPreMinZ+s.maxStep >= rMaxZ-satFilterEpsilon) ||
						(effPreMinZ >= rMaxZ-satFilterEpsilon && s.dZ < -satFilterEpsilon) {
						out.wallTopLip = true
					}
				}
				if clipPen < penetration {
					penetration = clipPen
				}
				if penetration <= 0.0 {
					out.pen = 0.0
					return true
				}
			}
			if penetration > minOverlap {
				penetration = minOverlap
			}
		}
	}

	out.pen = penetration
	return true
}

// staticFacesAddTriangleManifold emits either the single closest contact for KeepUpright entities or a clipped OBB
// multipoint manifold against static triangle rFace, falling back to a stabilized contact when clipping misses.
func (s *Cage) staticFacesAddTriangleManifold(fc *StaticFaceContact, rFace *Face, iMode ImpactMode) {
	rIFace := rFace.IFace
	if s.entity.KeepUpright() {
		px, py, pz := fc.contactX, fc.contactY, fc.contactZ
		if !fc.hasContact {
			px, py, pz = s.staticFacesProjectStabilizedContact(fc)
		}
		entry := s.addToBucketEntry(fc.bucket, nil, rIFace, fc.dist, fc.pen, fc.nX, fc.nY, fc.nZ, px, py, pz, fc.maxZ, iMode)
		if entry != nil && fc.bucket.IsWall() {
			entry.SetCornerOrigin(fc.cornerHit, fc.origNX, fc.origNY, fc.origNZ, fc.origAX, fc.origAY, fc.origAZ)
		}
		return
	}
	v0x, v0y, v0z := rFace.Get0()
	v1x, v1y, v1z := rFace.Get1()
	v2x, v2y, v2z := rFace.Get2()
	entCX, entCY, entCZ := s.entity.GetCenter()
	offX, offY, offZ := s.tX-entCX, s.tY-entCY, s.tZ-entCZ
	distStart := (s.cX-v0x)*fc.nX + (s.cY-v0y)*fc.nY + (s.cZ-v0z)*fc.nZ
	distTarget := (s.tX-v0x)*fc.nX + (s.tY-v0y)*fc.nY + (s.tZ-v0z)*fc.nZ
	extraPen := 0.0
	shiftToTX, shiftToTY, shiftToTZ := 0.0, 0.0, 0.0
	if distTarget < 0.0 {
		tau := 0.0
		if denom := distStart - distTarget; denom > 1e-12 && distStart > 0.0 {
			tau = math.Max(0.0, math.Min(1.0, distStart/denom))
		}
		hitX := s.cX + tau*s.dX
		hitY := s.cY + tau*s.dY
		hitZ := s.cZ + tau*s.dZ
		offX, offY, offZ = hitX-entCX, hitY-entCY, hitZ-entCZ
		shiftToTX, shiftToTY, shiftToTZ = s.tX-hitX, s.tY-hitY, s.tZ-hitZ
		extraPen = -distTarget
	}
	m := s.manifold
	if m.ComputeStaticTriangle(s.entity.BoundingBox, offX, offY, offZ, fc.nX, fc.nY, fc.nZ, v0x, v0y, v0z, v1x, v1y, v1z, v2x, v2y, v2z, fc.pen) {
		added := 0
		for pi := 0; pi < m.GetCount(); pi++ {
			ptX, ptY, ptZ, ptPen := m.GetPoint(pi)
			if extraPen > 0.0 {
				ptPen = math.Min(fc.pen, ptPen+extraPen)
				if pi == 0 && ptPen < fc.pen {
					ptPen = fc.pen
				}
			}
			if ptPen <= 0 {
				continue
			}
			ptX = math.Max(s.tX-s.eRadX, math.Min(s.tX+s.eRadX, ptX+shiftToTX))
			ptY = math.Max(s.tY-s.eRadY, math.Min(s.tY+s.eRadY, ptY+shiftToTY))
			ptZ = math.Max(s.tZ-s.eRadZ, math.Min(s.tZ+s.eRadZ, ptZ+shiftToTZ))
			entry := s.addToBucketEntry(fc.bucket, nil, rIFace, -ptPen, ptPen, fc.nX, fc.nY, fc.nZ, ptX, ptY, ptZ, fc.maxZ, iMode)
			if entry != nil && fc.bucket.IsWall() {
				entry.SetCornerOrigin(fc.cornerHit, fc.origNX, fc.origNY, fc.origNZ, fc.origAX, fc.origAY, fc.origAZ)
			}
			added++
		}
		if added > 0 {
			return
		}
	}
	if !fc.cornerHit {
		if activeMask := rFace.ActiveEdgeMask(); activeMask != EdgeAllActive && s.eRadX > 0 && s.eRadY > 0 && s.eRadZ > 0 {
			invRX, invRY, invRZ := 1.0/s.eRadX, 1.0/s.eRadY, 1.0/s.eRadZ
			_, _, _, feat := FeaturesClosestPointOnTriangle((v0x-s.tX)*invRX, (v0y-s.tY)*invRY, (v0z-s.tZ)*invRZ, (v1x-s.tX)*invRX, (v1y-s.tY)*invRY, (v1z-s.tZ)*invRZ, (v2x-s.tX)*invRX, (v2y-s.tY)*invRY, (v2z-s.tZ)*invRZ)
			if FeaturesIsInactiveTriangle(feat, activeMask) {
				return
			}
		}
	}
	px, py, pz := s.staticFacesProjectStabilizedContact(fc)
	entry := s.addToBucketEntry(fc.bucket, nil, rIFace, fc.dist, fc.pen, fc.nX, fc.nY, fc.nZ, px, py, pz, fc.maxZ, iMode)
	if entry != nil && fc.bucket.IsWall() {
		entry.SetCornerOrigin(fc.cornerHit, fc.origNX, fc.origNY, fc.origNZ, fc.origAX, fc.origAY, fc.origAZ)
	}
}

// staticFacesProjectStabilizedContact projects the stabilized single-point support onto the static face plane,
// clamped to the triangle's world AABB bounds.
func (s *Cage) staticFacesProjectStabilizedContact(fc *StaticFaceContact) (float64, float64, float64) {
	supX, supY, supZ := s.entity.GetStabilizedContactPoint(-fc.nX, -fc.nY, -fc.nZ)
	entCX, entCY, entCZ := s.entity.GetCenter()
	supX += s.tX - entCX
	supY += s.tY - entCY
	supZ += s.tZ - entCZ
	px, py, pz := fc.Project(supX, supY, supZ)
	if !s.entity.KeepUpright() {
		px = math.Max(s.tX-s.eRadX, math.Min(s.tX+s.eRadX, px))
		py = math.Max(s.tY-s.eRadY, math.Min(s.tY+s.eRadY, py))
		pz = math.Max(s.tZ-s.eRadZ, math.Min(s.tZ+s.eRadZ, pz))
	}
	return px, py, pz
}

// --- Slots, Buckets & Push-Chain Queries ---

// addToBucket adds a collision entry to the specified bucket and appends it to the active slot list.
func (s *Cage) addToBucket(bucket BucketType, rCage *Cage, rFace IFace, dist, pen, nX, nY, nZ, p0x, p0y, p0z float64, maxZ float64, iMode ImpactMode) bool {
	return s.addToBucketEntry(bucket, rCage, rFace, dist, pen, nX, nY, nZ, p0x, p0y, p0z, maxZ, iMode) != nil
}

// addToBucketEntry adds a collision entry to the selected bucket and tracks it in the cage slots.
// It returns the created entry, or nil if no entry was added.
func (s *Cage) addToBucketEntry(bucket BucketType, rCage *Cage, rFace IFace, dist, pen, nX, nY, nZ, p0x, p0y, p0z float64, maxZ float64, iMode ImpactMode) *Entry {
	s.cradle.SetDirty()
	entry := s.buckets[bucket].Add(bucket, s, rCage, rFace, dist, pen, nX, nY, nZ, p0x, p0y, p0z, maxZ, iMode)
	if entry != nil {
		s.slots.Add(entry)
		return entry
	}
	return nil
}

// GetSlots returns the cage's active collision slot collection.
func (s *Cage) GetSlots() *Slots {
	return s.slots
}

// GetSlotsLen returns the current number of active slots in the Cage.
func (s *Cage) GetSlotsLen() int { return s.slots.Len() }

// GetSlot returns the Entry at the specified index in the slots slice.
func (s *Cage) GetSlot(i int) *Entry { return s.slots.At(i) }

// BucketCount returns the number of entries in the specified bucket.
func (s *Cage) BucketCount(t BucketType) int { return s.buckets[t].Count() }

// HasEntryFor reports whether the specified bucket holds an active dynamic entry for entityId.
func (s *Cage) HasEntryFor(t BucketType, entityId uint64) bool {
	return s.buckets[t].HasEntryFor(entityId)
}

// IsBucketPenetrable reports whether pushing along bucket b's blocking direction is free of inelastic/pinned obstacles.
func (s *Cage) IsBucketPenetrable(b BucketType, from uint64) bool {
	return s.buckets[b].Penetrable(from, 0)
}

// IsBlockedAlong reports whether pushing this cage along unit direction (dirX, dirY, dirZ)
// pushes into any active or clamped static world face.
func (s *Cage) IsBlockedAlong(dirX, dirY, dirZ float64) bool {
	const wallBlockDotThreshold = -0.85
	if s.staticContact.IsBlockedAlong(dirX, dirY, dirZ, wallBlockDotThreshold) {
		return true
	}
	return s.slots.HasImpactInelastic(dirX, dirY, dirZ, wallBlockDotThreshold)
}

// HasFloor reports whether the collision cage has floor or multi-contact cradle support.
func (s *Cage) HasFloor() bool {
	if s.hasFloor {
		return true
	}
	if s.entity.KeepUpright() || s.slots.Len() < 2 {
		return false
	}
	return s.cradle.HasSupport(s.slots)
}

// --- Coordinate Translation & Geometry Accessors ---

// TranslateWorldToLocal transforms the world-space AABB of the ellipsoid to local space relative to the given delta offset.
func (s *Cage) TranslateWorldToLocal(slot int, deltaX, deltaY, deltaZ float64) *rigid_body.Entity {
	w := s.ellipsoidLocal[slot]
	from := s.ellipsoid.GetAABB()
	lMinX := from.GetMinX() - deltaX
	lMaxX := from.GetMaxX() - deltaX
	lMinY := from.GetMinY() - deltaY
	lMaxY := from.GetMaxY() - deltaY
	lMinZ := from.GetMinZ() - deltaZ
	lMaxZ := from.GetMaxZ() - deltaZ
	w.Rebuild(lMinX, lMinY, lMinZ, lMaxX-lMinX, lMaxY-lMinY, lMaxZ-lMinZ)
	return w
}

// TranslateCage transforms this cage's swept AABB into rCage's local space and returns the scratch entity and relative offsets.
func (s *Cage) TranslateCage(slot int, rCage *Cage) (aabb.IObject, float64, float64, float64) {
	lEnt := s.entity
	lOx, lOy, lOz := lEnt.GetCenter()
	lOx += s.dX
	lOy += s.dY
	lOz += s.dZ
	rEnt := rCage.GetEntity()
	rOx, rOy, rOz := rEnt.GetCenter()
	rDX, rDY, rDZ := rEnt.GetFrameDisplacement()
	rOx += rDX
	rOy += rDY
	rOz += rDZ

	from := s.ellipsoid.GetAABB()
	wMinX, wMaxX := from.GetMinX()-rOx, from.GetMaxX()-rOx
	wMinY, wMaxY := from.GetMinY()-rOy, from.GetMaxY()-rOy
	wMinZ, wMaxZ := from.GetMinZ()-rOz, from.GetMaxZ()-rOz
	if !lEnt.IsKinematic() && lEnt.IsOnGround() && s.dZ > -floorGroundTolerance {
		wMinZ -= floorGroundTolerance
	}

	wCx, wCy, wCz := (wMinX+wMaxX)*0.5, (wMinY+wMaxY)*0.5, (wMinZ+wMaxZ)*0.5
	wHx, wHy, wHz := (wMaxX-wMinX)*0.5, (wMaxY-wMinY)*0.5, (wMaxZ-wMinZ)*0.5

	a00, a01, a02, a10, a11, a12, a20, a21, a22 := rEnt.GetAxes()
	locCx := wCx*a00 + wCy*a01 + wCz*a02
	locCy := wCx*a10 + wCy*a11 + wCz*a12
	locCz := wCx*a20 + wCy*a21 + wCz*a22

	locHx := math.Abs(a00)*wHx + math.Abs(a01)*wHy + math.Abs(a02)*wHz
	locHy := math.Abs(a10)*wHx + math.Abs(a11)*wHy + math.Abs(a12)*wHz
	locHz := math.Abs(a20)*wHx + math.Abs(a21)*wHy + math.Abs(a22)*wHz

	w := s.ellipsoidLocal[slot]
	w.Rebuild(locCx-locHx, locCy-locHy, locCz-locHz, locHx*2.0, locHy*2.0, locHz*2.0)
	return w, rOx - lOx, rOy - lOy, rOz - lOz
}

// Translate updates the local ellipsoid of the given slot based on src's AABB and displacement offset.
func (s *Cage) Translate(slot int, src aabb.IObject, deltaX, deltaY, deltaZ float64) *rigid_body.Entity {
	w := s.ellipsoidLocal[slot]
	to := src.GetAABB()
	rLocCx := (to.GetMinX() + to.GetMaxX()) * 0.5
	rLocCy := (to.GetMinY() + to.GetMaxY()) * 0.5
	rLocCz := (to.GetMinZ() + to.GetMaxZ()) * 0.5
	rLocHx := (to.GetMaxX() - to.GetMinX()) * 0.5
	rLocHy := (to.GetMaxY() - to.GetMinY()) * 0.5
	rLocHz := (to.GetMaxZ() - to.GetMinZ()) * 0.5

	wCx, wCy, wCz := rLocCx+deltaX, rLocCy+deltaY, rLocCz+deltaZ
	wHx, wHy, wHz := rLocHx, rLocHy, rLocHz

	lEnt := s.entity
	if f, ok := src.(IFace); ok {
		nX, nY, nZ := f.GetNormal()
		if p := f.GetParentSolver(); p != nil {

			if rEnt := p.GetEntity(); rEnt != nil {
				rA00, rA01, rA02, rA10, rA11, rA12, rA20, rA21, rA22 := rEnt.GetAxes()
				wCx = rA00*rLocCx + rA10*rLocCy + rA20*rLocCz + deltaX
				wCy = rA01*rLocCx + rA11*rLocCy + rA21*rLocCz + deltaY
				wCz = rA02*rLocCx + rA12*rLocCy + rA22*rLocCz + deltaZ
				wHx = math.Abs(rA00)*rLocHx + math.Abs(rA10)*rLocHy + math.Abs(rA20)*rLocHz
				wHy = math.Abs(rA01)*rLocHx + math.Abs(rA11)*rLocHy + math.Abs(rA21)*rLocHz
				wHz = math.Abs(rA02)*rLocHx + math.Abs(rA12)*rLocHy + math.Abs(rA22)*rLocHz
				fnX, fnY, fnZ := nX, nY, nZ
				nX = rA00*fnX + rA10*fnY + rA20*fnZ
				nY = rA01*fnX + rA11*fnY + rA21*fnZ
				nZ = rA02*fnX + rA12*fnY + rA22*fnZ
				rDX, rDY, rDZ := rEnt.GetFrameDisplacement()
				wHx += math.Abs(rDX - s.dX)
				wHy += math.Abs(rDY - s.dY)
				wHz += math.Abs(rDZ - s.dZ)
			}
		}
		sx, sy, sz := s.sweptHalfExtents(lEnt)
		wHx += math.Abs(nX) * sx * 2.0
		wHy += math.Abs(nY) * sy * 2.0
		wHz += math.Abs(nZ) * sz * 2.0
	}

	lA00, lA01, lA02, lA10, lA11, lA12, lA20, lA21, lA22 := lEnt.GetAxes()
	lLocCx := wCx*lA00 + wCy*lA01 + wCz*lA02
	lLocCy := wCx*lA10 + wCy*lA11 + wCz*lA12
	lLocCz := wCx*lA20 + wCy*lA21 + wCz*lA22

	lLocHx := math.Abs(lA00)*wHx + math.Abs(lA01)*wHy + math.Abs(lA02)*wHz
	lLocHy := math.Abs(lA10)*wHx + math.Abs(lA11)*wHy + math.Abs(lA12)*wHz
	lLocHz := math.Abs(lA20)*wHx + math.Abs(lA21)*wHy + math.Abs(lA22)*wHz

	w.Rebuild(lLocCx-lLocHx, lLocCy-lLocHy, lLocCz-lLocHz, lLocHx*2.0, lLocHy*2.0, lLocHz*2.0)
	return w
}

// sweptHalfExtents returns the broad-phase half-extents for s without inflating yaw-invariant KeepUpright entities.
func (s *Cage) sweptHalfExtents(ent *rigid_body.Entity) (float64, float64, float64) {
	if ent.KeepUpright() {
		return s.eRadX, s.eRadY, s.eRadZ
	}
	sx, sy, sz := ent.GetSweptHalfExtents()
	if sx < s.eRadX {
		sx = s.eRadX
	}
	if sy < s.eRadY {
		sy = s.eRadY
	}
	if sz < s.eRadZ {
		sz = s.eRadZ
	}
	return sx, sy, sz
}

// overlapsTargetXY reports whether the target XY footprint at tX, tY overlaps [minX, maxX] x [minY, maxY].
func (s *Cage) overlapsTargetXY(minX, maxX, minY, maxY float64) bool {
	return s.tX+s.eRadX > minX && maxX > s.tX-s.eRadX && s.tY+s.eRadY > minY && maxY > s.tY-s.eRadY
}

// GetObject returns the object associated with the cage.
func (s *Cage) GetObject() aabb.IObject {
	return s.object
}

// GetEntity returns the physics entity associated with the collision cage.
func (s *Cage) GetEntity() *rigid_body.Entity {
	return s.entity
}

// GetSolver returns the owning Solver bound to this cage, or nil when unbound.
func (s *Cage) GetSolver() *Solver {
	return s.solver
}

// GetVolumeObject returns the cage volume object, or nil if no volume object is set.
func (s *Cage) GetVolumeObject() aabb.IObject { return s.volumeObj }

// GetAABB returns the axis-aligned bounding box (AABB) representing the broad-phase collision geometry of the cage.
func (s *Cage) GetAABB() *aabb.AABB { return s.ellipsoid.GetAABB() }

// GetRad retrieves the ellipsoid radii along the X, Y, and Z axes.
func (s *Cage) GetRad() (float64, float64, float64) { return s.eRadX, s.eRadY, s.eRadZ }

// GetRadZ returns the cage's vertical half-extent along Z.
func (s *Cage) GetRadZ() float64 { return s.eRadZ }

// GetC returns the start-of-step center coordinates (cX, cY, cZ) of the Cage.
func (s *Cage) GetC() (float64, float64, float64) { return s.cX, s.cY, s.cZ }

// GetBaseZ returns the start-of-step base Z coordinate (cZ - eRadZ).
func (s *Cage) GetBaseZ() float64 { return s.cZ - s.eRadZ }

// GetT retrieves the target center coordinates (tX, tY, tZ) of the Cage.
func (s *Cage) GetT() (float64, float64, float64) { return s.tX, s.tY, s.tZ }

// GetTZ returns the cage's target center Z coordinate.
func (s *Cage) GetTZ() float64 { return s.tZ }

// GetCurrBaseZ returns the target base Z coordinate (tZ - eRadZ).
func (s *Cage) GetCurrBaseZ() float64 { return s.tZ - s.eRadZ }

// GetDisplacement returns the pre-collision step displacement along the X, Y, and Z axes.
func (s *Cage) GetDisplacement() (float64, float64, float64) { return s.stepDX, s.stepDY, s.stepDZ }

// GetNetDisplacement returns the net center shift across the entire tick from start-of-step (cX, cY, cZ).
func (s *Cage) GetNetDisplacement() (float64, float64, float64) {
	curX, curY, curZ := s.entity.GetCenter()
	return curX - s.cX, curY - s.cY, curZ - s.cZ
}
