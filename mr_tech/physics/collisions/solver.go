package collisions

import (
	"fmt"
	"math"

	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

type CollisionT func(other aabb.IObject, energy float64)

type HookT func()

func noopHook() {}

func noopSolverCollision(_ aabb.IObject, _ float64) {}

// Solver manages physics simulation state for an object, including movement, collisions, and sleeping behavior.
type Solver struct {
	maxStep              float64
	cage                 *Cage
	object               aabb.IObject
	entity               *rigid_body.Entity
	location             aabb.IObject
	isActive             bool
	ignoreStatic         bool
	canSleep             bool
	stagedEpoch          uint64
	solverIdx            int
	pendingStepZ         float64
	onElasticCollision   CollisionT
	onInelasticCollision CollisionT
	beforePrepare        HookT
	afterPrepare         HookT
	afterApply           HookT
	hasBeforePrepare     bool
	hasAfterPrepare      bool
}

// NewSolver creates a Solver for the given entity and object with movement and collision settings.
func NewSolver(dynamic bool, mass, restitution, friction float64, restCombine, frictionCombine int, gForce float64) *Solver {
	s := &Solver{
		entity:               rigid_body.NewEntity(mass, restitution, friction, restCombine, frictionCombine, gForce),
		cage:                 nil,
		maxStep:              0,
		solverIdx:            -1,
		onElasticCollision:   noopSolverCollision,
		onInelasticCollision: noopSolverCollision,
		canSleep:             true,
		location:             nil,
		isActive:             true,
		beforePrepare:        noopHook,
		afterPrepare:         noopHook,
		afterApply:           noopHook,
	}
	if dynamic {
		s.cage = NewCageSequence()
	}
	s.object = s.entity
	return s
}

// NewSolverConcrete creates a static Solver configured with concrete-like collision material properties.
func NewSolverConcrete() *Solver {
	const concreteMass = 0.0
	const concreteRestitution = 0.0
	const concreteFriction = 0.2
	const concreteGForce = 9.8
	solver := NewSolver(false, concreteMass, concreteRestitution, concreteFriction, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), concreteGForce)
	return solver
}

// Setup initializes the solver with the given object and stores its entity.
func (t *Solver) Setup(object aabb.IObject) error {
	if object == nil {
		return fmt.Errorf("nil object in solver")
	}
	t.object = object
	if t.cage != nil {
		if err := t.cage.Setup(t); err != nil {
			return err
		}
	}
	return nil
}

// IsDynamic returns whether the solver is configured for dynamic motion.
func (t *Solver) IsDynamic() bool {
	return t.cage != nil
}

// Rebuild updates the solver entity bounds, centroid, and inertia tensor from the provided values.
func (t *Solver) Rebuild(minX, minY, minZ float64, w, h, d float64, cx, cy, cz float64, ixx, ixy, ixz, iyy, iyz, izz float64) {
	ent := t.entity
	if t.IsDynamic() {
		ent.SetSizeCentered(w, h, d)
		localMidX := minX + w*0.5
		localMidY := minY + h*0.5
		localMidZ := minZ + d*0.5
		ent.SetCentroidLocal(cx-localMidX, cy-localMidY, cz-localMidZ)
		ent.SetInertia(ixx, ixy, ixz, iyy, iyz, izz)
		return
	}
	ent.Rebuild(minX, minY, minZ, w, h, d)
	ent.SetCentroid(cx, cy, cz)
	ent.SetInertia(ixx, ixy, ixz, iyy, iyz, izz)
}

// SetElasticCollision sets the callback invoked when an elastic collision is handled.
func (t *Solver) SetElasticCollision(c CollisionT) {
	t.onElasticCollision = c
}

// SetInelasticCollision sets the callback invoked for inelastic collisions.
func (t *Solver) SetInelasticCollision(c CollisionT) {
	t.onInelasticCollision = c
}

// NotifyTouch dispatches a zero-energy contact notification to the elastic collision handler.
func (t *Solver) NotifyTouch(other aabb.IObject) {
	t.onElasticCollision(other, 0.0)
}

// SetPrepareHooks configures callbacks invoked immediately before and after StagePrepare.
func (t *Solver) SetPrepareHooks(before, after HookT) {
	t.hasBeforePrepare = before != nil
	if !t.hasBeforePrepare {
		before = noopHook
	}
	t.hasAfterPrepare = after != nil
	if !t.hasAfterPrepare {
		after = noopHook
	}
	t.beforePrepare = before
	t.afterPrepare = after
}

// SetApplyHook configures a callback invoked at the end of StageApply.
func (t *Solver) SetApplyHook(after HookT) {
	if after == nil {
		after = noopHook
	}
	t.afterApply = after
}

// GetCage returns the collision cage managed by this solver.
func (t *Solver) GetCage() *Cage {
	return t.cage
}

// GetEntity returns the rigid-body entity managed by this solver.
func (t *Solver) GetEntity() *rigid_body.Entity {
	return t.entity
}

// GetObject returns the object associated with the solver.
func (t *Solver) GetObject() aabb.IObject {
	return t.object
}

// GetLocation returns the current static container location recorded for this solver.
func (t *Solver) GetLocation() aabb.IObject {
	return t.location
}

// SetLocation sets the location object for the solver.
func (t *Solver) SetLocation(location aabb.IObject) {
	t.location = location
}

// IsActive reports whether the solver is currently active.
func (t *Solver) IsActive() bool {
	return t.isActive
}

// SetActive updates whether the solver is active.
func (t *Solver) SetActive(active bool) {
	t.isActive = active
}

// SetIgnoreStatic configures whether this solver skips static world geometry queries and clamping.
func (t *Solver) SetIgnoreStatic(ignore bool) {
	t.ignoreStatic = ignore
}

// IgnoresStatic reports whether this solver skips static world geometry collisions.
func (t *Solver) IgnoresStatic() bool {
	return t.ignoreStatic
}

// GetMaxStep returns the maximum step value used by the solver.
func (t *Solver) GetMaxStep() float64 {
	return t.maxStep
}

// SetMaxStep sets the maximum step value used by the solver.
func (t *Solver) SetMaxStep(maxStep float64) {
	t.maxStep = maxStep
}

// SetCanSleep sets whether the solver can sleep.
func (t *Solver) SetCanSleep(canSleep bool) {
	t.canSleep = canSleep
}

// CanSleep reports whether the solver is allowed to enter the sleep state.
func (t *Solver) CanSleep() bool {
	return t.canSleep
}

// IsSleeping reports whether the solver's entity is currently sleeping.
func (t *Solver) IsSleeping() bool {
	return t.entity.IsSleeping()
}

// WakeUp wakes the solver's entity from its sleeping state.
func (t *Solver) WakeUp() {
	t.entity.WakeUp()
}

// EnterSleep puts the solver to sleep and clears pending displacement.
func (t *Solver) EnterSleep() {
	t.entity.SetSleeping(true)
	t.cage.ZeroDisplacement()
}

// SetCollisionGroup sets a non-zero self-collision exclusion group ID on the solver's cage.
func (t *Solver) SetCollisionGroup(group uint64) {
	if t.cage != nil {
		t.cage.SetCollisionGroup(group)
	}
}

// GetCollisionGroup returns this solver's self-collision exclusion group ID (0 when none).
func (t *Solver) GetCollisionGroup() uint64 {
	if t.cage == nil {
		return 0
	}
	return t.cage.GetCollisionGroup()
}

// UpdateSleepState updates the entity sleep state from sleep eligibility and cage push offset.
func (t *Solver) UpdateSleepState() bool {
	return t.UpdateSleepStateWithSupport(false)
}

// UpdateSleepStateWithSupport updates sleep state, optionally honoring joint-derived ground support.
func (t *Solver) UpdateSleepStateWithSupport(externalSupport bool) bool {
	var px, py, pz float64
	if externalSupport || !t.entity.KeepUpright() {
		px, py, pz = t.cage.GetNetDisplacement()
	} else {
		px, py, pz = t.cage.GetPushOffset()
	}
	pushSq := px*px + py*py + pz*pz
	return t.entity.UpdateSleepStateWithSupport(t.CanSleep(), pushSq, externalSupport)
}

// SetSolverIndex records this solver's active index for the current solver tick.
func (t *Solver) SetSolverIndex(idx int) {
	t.solverIdx = idx
}

// GetSolverIndex returns this solver's active index in the current solver tick, or -1 when inactive.
func (t *Solver) GetSolverIndex() int {
	return t.solverIdx
}

// SetPendingStepZ stores a pending vertical step-up candidate computed in StageApply.
func (t *Solver) SetPendingStepZ(stepZ float64) {
	t.pendingStepZ = stepZ
}

// ConsumePendingStepZ returns and clears any pending vertical step-up candidate.
func (t *Solver) ConsumePendingStepZ() float64 {
	v := t.pendingStepZ
	t.pendingStepZ = 0
	return v
}

// NeedsStaticClamp reports whether this solver allows static clamping and its cage moved since the last clamp baseline.
func (t *Solver) NeedsStaticClamp() bool {
	if t.ignoreStatic {
		return false
	}
	return t.cage.StaticFacesNeedsClamp()
}

// resolveStaticContact resolves velocity and inelastic penetration on t.entity and advances t.cage's sweep target.
func (t *Solver) resolveStaticContact(nx, ny, nz, pen float64) bool {
	p, ok := t.entity.ResolveStaticClamp(nx, ny, nz, pen)
	if !ok {
		return false
	}
	t.cage.StaticFacesAdvanceClampTarget(nx*p, ny*p, nz*p)
	return true
}

// StaticFaceClamp evaluates a single static face against lAABB and resolves any penetration on t.entity.
func (t *Solver) StaticFaceClamp(lAABB *aabb.AABB, rFace IFace) bool {
	nx, ny, nz, pen, floorHit, apply := t.cage.StaticFacesEvalClamp(lAABB, rFace)
	if floorHit {
		t.entity.SetOnGround(true)
	}
	if !apply {
		return false
	}
	return t.resolveStaticContact(nx, ny, nz, pen)
}

// ClampCachedStaticFaces resolves static face clamping against all faces stored in t.cage's broadphase cache.
func (t *Solver) ClampCachedStaticFaces(lAABB *aabb.AABB) bool {
	moved := false
	cage := t.cage
	n := cage.StaticFacesCachedLen()
	for i := 0; i < n; i++ {
		nx, ny, nz, pen, floorHit, apply := cage.StaticFacesEvalCachedAt(i, lAABB)
		if floorHit {
			t.entity.SetOnGround(true)
		}
		if apply && t.resolveStaticContact(nx, ny, nz, pen) {
			moved = true
		}
	}
	return moved
}

// StaticFaceFlushClamp resolves deferred corner clamp contacts queued during static clamping.
func (t *Solver) StaticFaceFlushClamp(lAABB *aabb.AABB) bool {
	moved := false
	cage := t.cage
	n := cage.StaticFacesClampCornersLen()
	for i := 0; i < n; i++ {
		nx, ny, nz, pen, apply := cage.StaticFacesEvalFlushClampCornerAt(i, lAABB)
		if apply && t.resolveStaticContact(nx, ny, nz, pen) {
			moved = true
		}
	}
	cage.StaticFacesClearFlushClampCorners()
	return moved
}

// ApplySafeStepUp verifies vertical headroom for a step-up before keeping it so beveled walls under
// ceilings or overhangs do not launch the entity into ceiling clamps that kick it backward.
func (t *Solver) ApplySafeStepUp(stepZ float64, clampStatic ClampStaticFn) {
	ent := t.entity
	cage := t.cage
	preX, preY, preZ := ent.GetCenter()
	preVX, preVY, preVZ := ent.GetVelocity()
	origCX, origCY, origCZ, origHasFloor := cage.StaticFacesGetClampState()

	cage.StaticFacesRestoreClampState(preX, preY, preZ, origHasFloor)
	ent.AddTo(0, 0, stepZ)
	clampStatic(cage)
	postX, postY, postZ := ent.GetCenter()

	dzAfter := postZ - preZ
	dXY := math.Hypot(postX-preX, postY-preY)
	if dzAfter < stepZ-0.25 || dXY > 2.0 {
		ent.AddTo(preX-postX, preY-postY, preZ-postZ)
		ent.SetV(preVX, preVY, preVZ)
		cage.StaticFacesRestoreClampState(origCX, origCY, origCZ, origHasFloor)
		return
	}
	ent.SetV(preVX, preVY, preVZ)
	cage.StaticFacesRestoreClampState(origCX, origCY, origCZ, origHasFloor)
}

// TryMarkStaged marks this solver for epoch and returns true only on the first call per epoch.
func (t *Solver) TryMarkStaged(epoch uint64) bool {
	if t.stagedEpoch == epoch {
		return false
	}
	t.stagedEpoch = epoch
	return true
}

// StagePrepareBefore invokes any registered pre-prepare hook before entity kinematics run.
func (t *Solver) StagePrepareBefore() {
	if t.hasBeforePrepare {
		t.beforePrepare()
	}
}

// StagePreparePhysics integrates entity motion and rebuilds the collision cage for session without shared state writes.
func (t *Solver) StagePreparePhysics(session uint64) {
	ent := t.entity
	preX, preY, preZ := ent.GetCenter()
	ent.ClearActiveContact()
	ent.ClearPreSolve()
	ent.Update()
	postX, postY, postZ := ent.GetCenter()
	if (postX != preX || postY != preY || postZ != preZ) && !t.cage.HasSpawnOrigin() {
		t.cage.SetSpawnOrigin(preX, preY, preZ)
	}
	t.cage.Rebuild(t.maxStep, session)
}

// StagePrepareAfter invokes any registered post-prepare hook after cage rebuild.
func (t *Solver) StagePrepareAfter() {
	if t.hasAfterPrepare {
		t.afterPrepare()
	}
}

// StagePrepare resets transient contact state, updates the entity, and rebuilds its cage for the session.
func (t *Solver) StagePrepare(session uint64) {
	t.beforePrepare()
	t.StagePreparePhysics(session)
	t.afterPrepare()
}

// StageWarmStart reapplies cached contact impulses for valid collision slots to improve solver convergence.
func (t *Solver) StageWarmStart() {
	slotsLen := t.cage.GetSlotsLen()
	if slotsLen == 0 {
		return
	}

	for i := 0; i < slotsLen; i++ {
		slot := t.cage.GetSlot(i)
		rParentEnt := t.resolveSlotPartner(slot)
		if rParentEnt == nil {
			continue
		}
		acc := slot.GetSolverState()
		if acc.GetNormal() <= 0.0 {
			continue
		}
		nX, nY, nZ := slot.GetNormal()
		pX, pY, pZ := slot.GetPoint()
		t.entity.WarmStartImpact(rParentEnt, nX, nY, nZ, pX, pY, pZ, acc)
	}
}

// StageResolve resolves accumulated impact and friction impulses for all valid contact slots.
func (t *Solver) StageResolve() {
	slotsLen := t.cage.GetSlotsLen()
	if slotsLen == 0 {
		return
	}

	for i := 0; i < slotsLen; i++ {
		slot := t.cage.GetSlot(i)
		rParentEnt := t.resolveSlotPartner(slot)
		if rParentEnt == nil {
			continue
		}
		// Risoluzione Impulsi e Attrito (Fase Cinetica) con Proprietà Esplicite del Materiale di Contatto.
		nX, nY, nZ := slot.GetNormal()
		pX, pY, pZ := slot.GetPoint()
		acc := slot.GetSolverState()
		t.entity.ResolveImpactAccumulated(rParentEnt, nX, nY, nZ, pX, pY, pZ, acc)
	}
}

// StageApply applies the cage displacement, records the current location, and marks the cage as applied.
// StageApply processes impact slots to emit collision callbacks and compute any pending step-up adjustment.
func (t *Solver) StageApply() {
	if location := t.cage.GetVolumeObject(); location != nil {
		t.location = location
	}
	// Spostiamo l'oggetto usando il vettore pre-urto. Questo porta AABB esattamente nel punto (tX, tY, tZ) dove la gabbia ha misurato la compenetrazione.
	dx, dy, dz := t.cage.GetDisplacement()
	t.entity.AddTo(dx, dy, dz)
	t.cage.SetApplied()

	var lastElasticId, lastInelasticId, lastStepId uint64
	hasElasticId, hasInelasticId, hasStepId := false, false, false
	stepZ := 0.0
	for i := 0; i < t.cage.GetSlotsLen(); i++ {
		slot := t.cage.GetSlot(i)
		switch slot.GetImpactMode() {
		case ImpactStep:
			tz := t.cage.GetTZ()
			rz := t.cage.GetRadZ()
			_, _, pz := t.cage.GetPushOffset()
			if cand := slot.GetMaxZ() - (tz - rz + pz + stepZ); cand > 0 {
				stepZ += cand
			}
			if rCage := slot.GetRCage(); rCage != nil && rCage.GetEntity().IsKinematic() {
				rId := rCage.GetEntity().GetId()
				if !hasStepId || lastStepId != rId {
					rCage.GetSolver().NotifyTouch(t.object)
					lastStepId = rId
					hasStepId = true
				}
			}
		case ImpactElastic:
			rCage := slot.GetRCage()
			rEnt := rCage.GetEntity()
			rId := rEnt.GetId()
			if !hasElasticId || lastElasticId != rId {
				bestNX, bestNY, bestNZ, bestPX, bestPY, bestPZ, bestEnergy := t.bestElasticImpact(i, rId, rEnt)
				t.entity.SetActiveContact(bestNX, bestNY, bestNZ, bestPX, bestPY, bestPZ)
				t.onElasticCollision(rCage.GetObject(), bestEnergy)
				t.entity.ClearActiveContact()
				lastElasticId = rId
				hasElasticId = true
			}
		case ImpactInelastic:
			rParent := slot.GetRemoteFace().GetParentSolver()
			if rParent != nil {
				rId := rParent.GetEntity().GetId()
				if !hasInelasticId || lastInelasticId != rId {
					bestNX, bestNY, bestNZ, bestPX, bestPY, bestPZ, bestEnergy := t.bestInelasticImpact(i, rId)
					t.entity.SetActiveContact(bestNX, bestNY, bestNZ, bestPX, bestPY, bestPZ)
					// Use the Volume (parent) if available, otherwise fall back to sector object
					collObj := rParent.GetObject()
					if remoteFace := slot.GetRemoteFace(); remoteFace != nil {
						if parent := remoteFace.GetParent(); parent != nil {
							if obj, ok := parent.(aabb.IObject); ok {
								collObj = obj
							}
						}
					}
					t.onInelasticCollision(collObj, bestEnergy)
					t.entity.ClearActiveContact()
					lastInelasticId = rId
					hasInelasticId = true
				}
			}
		}
	}
	for ti := 0; ti < t.cage.TouchPartnersLen(); ti++ {
		if partner := t.cage.TouchPartnerAt(ti); partner.GetEntity().IsKinematic() {
			partner.GetSolver().NotifyTouch(t.object)
		}
	}
	if t.maxStep > 0 && stepZ > t.maxStep {
		stepZ = t.maxStep
	}
	t.SetPendingStepZ(stepZ)
	t.afterApply()
}

// StageResolvePosition resolves remaining penetration for elastic contacts and static world geometry.
// It applies constrained positional corrections and clamps normal velocity when only one body can move.
func (t *Solver) StageResolvePosition() {
	slotsLen := t.cage.GetSlotsLen()
	if slotsLen == 0 {
		return
	}
	targetBaseZ := t.cage.GetTZ() - t.cage.GetRadZ()
	selfMaxZ := t.cage.GetTZ() + t.cage.GetRadZ()
	selfFloor := t.cage.HasFloor()
	for i := 0; i < slotsLen; i++ {
		slot := t.cage.GetSlot(i)
		if slot.GetImpactMode() != ImpactElastic {
			continue
		}
		rEnt := t.resolveSlotPartner(slot)
		if rEnt == nil {
			continue
		}
		nX, nY, nZ := slot.GetNormal()
		rCage := slot.GetRCage()
		sPushX, sPushY, sPushZ := t.cage.GetPushOffset()
		rPushX, rPushY, rPushZ := rCage.GetPushOffset()
		alreadyResolved := (sPushX-rPushX)*nX + (sPushY-rPushY)*nY + (sPushZ-rPushZ)*nZ
		pen := clampUpwardPenetration(slot.GetPenetration(), alreadyResolved, nZ, slot.GetMaxZ()+rPushZ, targetBaseZ+sPushZ, sPushZ)
		if nZ < -0.70 && rPushZ > 0.0 && pen > 0.0 {
			pen = clampUpwardPenetration(pen, 0, -nZ, selfMaxZ+sPushZ, rCage.GetTZ()-rCage.GetRadZ()+rPushZ, rPushZ)
		}
		if pen > 0 {
			otherBlocked := rCage.IsBlockedAlong(-nX, -nY, -nZ)
			selfBlocked := t.cage.IsBlockedAlong(nX, nY, nZ)
			var otherMovable, selfMovable bool
			if !t.entity.KeepUpright() && !rEnt.KeepUpright() {
				otherMovable = !otherBlocked
				selfMovable = !selfBlocked
				if !selfMovable && !otherMovable {
					// When both 6-DoF bodies contact static surfaces, keep resolving overlap;
					// the per-iteration static clamp sweep projects out any wall/floor encroachment.
					selfMovable = true
					otherMovable = true
				}
			} else {
				b := slot.GetBucket()
				otherMovable = !otherBlocked && rCage.IsBucketPenetrable(b, t.entity.GetId())
				selfMovable = !selfBlocked && t.cage.IsBucketPenetrable(b.Opposite(), rEnt.GetId())
			}
			t.entity.ResolveElasticPenetrationConstrained(rEnt, selfFloor, rCage.HasFloor(), nX, nY, nZ, pen, selfMovable, otherMovable)
			if !otherMovable && selfMovable && t.entity.KeepUpright() {
				t.entity.ClampNormalVelocity(nX, nY, nZ)
			} else if !selfMovable && otherMovable && rEnt.KeepUpright() {
				rEnt.ClampNormalVelocity(-nX, -nY, -nZ)
			}
		}
	}

	// Resolve immutable static walls, floors, and ceilings after elastic pushes to prevent sinking into world geometry.
	for i := 0; i < slotsLen; i++ {
		slot := t.cage.GetSlot(i)
		if slot.GetImpactMode() != ImpactInelastic {
			continue
		}
		nX, nY, nZ := slot.GetNormal()
		sPushX, sPushY, sPushZ := t.cage.GetPushOffset()
		alreadyResolved := sPushX*nX + sPushY*nY + sPushZ*nZ
		pen := clampUpwardPenetration(slot.GetPenetration(), alreadyResolved, nZ, slot.GetMaxZ(), targetBaseZ+sPushZ, sPushZ)
		if pen > 0 {
			t.entity.ResolveInelasticPenetration(nX, nY, nZ, pen)
			if t.entity.KeepUpright() {
				t.entity.ClampNormalVelocity(nX, nY, nZ)
			}
		}
	}
}

// bestElasticImpact finds the elastic contact with the highest normal kinetic impact for the remote entity.
// It scans consecutive matching slots starting at start and returns the best normal, point, and energy.
func (t *Solver) bestElasticImpact(start int, rId uint64, rEnt *rigid_body.Entity) (bestNX, bestNY, bestNZ, bestPX, bestPY, bestPZ, bestEnergy float64) {
	first := t.cage.GetSlot(start)
	bestNX, bestNY, bestNZ = first.GetNormal()
	bestPX, bestPY, bestPZ = first.GetPoint()
	bestEnergy = t.entity.ComputeNormalKineticImpactAt(rEnt, bestNX, bestNY, bestNZ, bestPX, bestPY, bestPZ)
	for j := start + 1; j < t.cage.GetSlotsLen(); j++ {
		s2 := t.cage.GetSlot(j)
		if s2.GetImpactMode() != ImpactElastic || s2.GetRCage().GetEntity().GetId() != rId {
			break
		}
		nx2, ny2, nz2 := s2.GetNormal()
		px2, py2, pz2 := s2.GetPoint()
		if candE := t.entity.ComputeNormalKineticImpactAt(rEnt, nx2, ny2, nz2, px2, py2, pz2); candE > bestEnergy {
			bestEnergy = candE
			bestNX, bestNY, bestNZ = nx2, ny2, nz2
			bestPX, bestPY, bestPZ = px2, py2, pz2
		}
	}
	return bestNX, bestNY, bestNZ, bestPX, bestPY, bestPZ, bestEnergy
}

// bestInelasticImpact returns the inelastic contact with the greatest static normal kinetic impact.
// It scans consecutive slots from start for the same remote entity and stops at the first nonmatching slot.
func (t *Solver) bestInelasticImpact(start int, rId uint64) (bestNX, bestNY, bestNZ, bestPX, bestPY, bestPZ, bestEnergy float64) {
	first := t.cage.GetSlot(start)
	bestNX, bestNY, bestNZ = first.GetNormal()
	bestPX, bestPY, bestPZ = first.GetPoint()
	bestEnergy = t.entity.ComputeStaticNormalKineticImpactAt(bestNX, bestNY, bestNZ, bestPX, bestPY, bestPZ)
	for j := start + 1; j < t.cage.GetSlotsLen(); j++ {
		s2 := t.cage.GetSlot(j)
		if s2.GetImpactMode() != ImpactInelastic {
			break
		}
		p2 := s2.GetRemoteFace().GetParentSolver()
		if p2 == nil || p2.GetEntity().GetId() != rId {
			break
		}
		nx2, ny2, nz2 := s2.GetNormal()
		px2, py2, pz2 := s2.GetPoint()
		if candE := t.entity.ComputeStaticNormalKineticImpactAt(nx2, ny2, nz2, px2, py2, pz2); candE > bestEnergy {
			bestEnergy = candE
			bestNX, bestNY, bestNZ = nx2, ny2, nz2
			bestPX, bestPY, bestPZ = px2, py2, pz2
		}
	}
	return bestNX, bestNY, bestNZ, bestPX, bestPY, bestPZ, bestEnergy
}

// resolveSlotPartner returns the remote entity for a contact slot, or nil when the slot should not be solved.
func (t *Solver) resolveSlotPartner(slot *Entry) *rigid_body.Entity {
	if slot.GetImpactMode() == ImpactStep {
		return nil
	}
	if rCage := slot.GetRCage(); rCage != nil {
		rParentEnt := rCage.GetEntity()
		// Each active dynamic pair is solved once per solver pass by the canonical owner.
		if t.entity.GetId() > rParentEnt.GetId() {
			if rCage.GetSolver().GetSolverIndex() >= 0 && rCage.HasEntryFor(slot.GetBucket().Opposite(), t.entity.GetId()) {
				return nil
			}
		}
		return rParentEnt
	}
	rFace := slot.GetRemoteFace()
	rParent := rFace.GetParentSolver()
	if rParent == nil {
		return nil
	}
	return rParent.GetEntity()
}

// clampUpwardPenetration subtracts resolved penetration and limits upward correction to remaining vertical space.
// It returns zero when no upward space remains, otherwise the adjusted penetration.
func clampUpwardPenetration(pen, alreadyResolved, nZ, maxZ, currentBaseZ, sPushZ float64) float64 {
	pen -= alreadyResolved
	if pen > 0 && sPushZ > 0.0 && nZ > 0.70 {
		remZ := maxZ - currentBaseZ
		if remZ <= 0.0 {
			return 0.0
		}
		if maxPen := remZ / nZ; pen > maxPen {
			return maxPen
		}
	}
	return pen
}
