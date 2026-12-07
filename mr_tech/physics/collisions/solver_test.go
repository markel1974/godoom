package collisions

import (
	"math"
	"testing"
	"time"

	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

type solverParentFace struct {
	*testFace
	parent *Solver
}

func (f *solverParentFace) GetParent() *Solver       { return f.parent }
func (f *solverParentFace) GetParentSolver() *Solver { return f.parent }

func noopCollision(aabb.IObject, float64) {}

func newConfiguredSolver(obj *testObject, location aabb.IObject, maxStep float64, canSleep bool, onElastic, onInelastic CollisionT) *Solver {
	s := obj.solver
	s.SetLocation(location)
	s.SetMaxStep(maxStep)
	s.SetCanSleep(canSleep)
	s.SetElasticCollision(onElastic)
	s.SetInelasticCollision(onInelastic)
	return s
}

func TestSolverResolvePartnerRespectsPartnerSolverIndex(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	// Partner with lower entity ID (< self ID) mimics sleeping/inactive body not participating in the solver tick.
	objA := newTestUprightObject(0, 0, 20, 20, 20, 40)
	objB := newTestUprightObject(0, 0, 50, 20, 20, 40)
	if objB.GetEntity().GetId() <= objA.GetEntity().GetId() {
		t.Fatalf("expected second entity id (%d) > first (%d)", objB.GetEntity().GetId(), objA.GetEntity().GetId())
	}

	solverA := newConfiguredSolver(objA, nil, 0, true, noopCollision, noopCollision)
	solverB := newConfiguredSolver(objB, nil, 0, true, noopCollision, noopCollision)
	cageA := solverA.GetCage()
	cageB := solverB.GetCage()

	solverA.StagePrepare(1)
	solverB.StagePrepare(1)

	// Record mutual contact on opposite buckets, with cageA not active in this tick (solverIndex == -1).
	eA := cageA.buckets[BucketCeiling].Add(BucketCeiling, cageA, cageB, nil, -0.1, 0.1, 0, 0, -1, 0, 0, 30, 60, ImpactElastic)
	eB := cageB.buckets[BucketFloor].Add(BucketFloor, cageB, cageA, nil, -0.1, 0.1, 0, 0, 1, 0, 0, 30, 40, ImpactElastic)
	if eA == nil || eB == nil {
		t.Fatalf("expected symmetric slots")
	}

	// Because cageA is inactive in this tick (solverIndex == -1), solverB must resolve the contact instead of skipping it.
	solverA.SetSolverIndex(-1)
	solverB.SetSolverIndex(0)
	if partner := solverB.resolveSlotPartner(eB); partner != objA.GetEntity() {
		t.Fatalf("expected inactive lower-ID partner to be resolved by solverB, got %v", partner)
	}

	// When both bodies are active in the tick, only canonical owner (lower ID: solverA) resolves the pair.
	solverA.SetSolverIndex(0)
	solverB.SetSolverIndex(1)
	if partner := solverB.resolveSlotPartner(eB); partner != nil {
		t.Fatalf("expected solverB to defer pair to active lower-ID owner solverA, got %v", partner)
	}
	if partner := solverA.resolveSlotPartner(eA); partner != objB.GetEntity() {
		t.Fatalf("expected lower-ID owner solverA to resolve pair, got %v", partner)
	}
}

func TestSolverLocationUpdateAndCallbacks(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	initLoc := newTestUprightObject(0, 0, 0, 10, 10, 10)
	newLoc := newTestUprightObject(0, 0, 0, 10, 10, 10)
	s := NewSolver(true, 80.0, 0.0, 0.2, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 490.0)
	ent := s.GetEntity()
	ent.Rebuild(-10, -10, 0, 20, 20, 40)
	ent.SetKeepUpright(true)
	ent.LockUpright()
	ent.SetOnGround(false)
	ent.SetV(0, 0, -500)
	obj := &testObject{solver: s, ent: ent, box: aabb.NewAABB()}
	_ = s.Setup(obj)
	other := newTestUprightObject(0, 0, 50, 20, 20, 40)

	rCage := newTestCage(13, other)
	elasticCalls := 0
	inelasticCalls := 0
	var inelasticEnergy float64
	solver := newConfiguredSolver(obj, initLoc, 10.0, false,
		func(aabb.IObject, float64) { elasticCalls++ },
		func(_ aabb.IObject, energy float64) {
			inelasticCalls++
			inelasticEnergy = energy
		},
	)
	cage := solver.GetCage()
	if solver.GetLocation() != initLoc {
		t.Fatalf("expected initial location %v, got %v", initLoc, solver.GetLocation())
	}

	solver.StagePrepare(1)
	obj.GetEntity().SnapshotPreSolve()
	rCage.Rebuild(0, 1)

	floorFace := &solverParentFace{
		testFace: newTestFace([3]float64{-20, -20, 1}, [3]float64{20, -20, 1}, [3]float64{0, 20, 1}, 0, 0, 1),
		parent:   newLoc.solver,
	}
	cage.AddFace(floorFace, nil)
	cage.Commit(nil)
	if !cage.addToBucket(BucketCeiling, rCage, nil, -0.1, 0.1, 0, 0, -1, 0, 0, 30, 60, ImpactElastic) {
		t.Fatalf("expected elastic slot to be recorded")
	}

	vz := obj.GetEntity().GetVz()
	expectedEnergy := 0.5 * 80.0 * (vz / 50.0) * (vz / 50.0)
	solver.StageApply()
	if solver.GetLocation() != newLoc.solver.GetObject() {
		t.Fatalf("expected updated location %v after StageApply, got %v", newLoc.solver.GetObject(), solver.GetLocation())
	}
	if elasticCalls != 1 || inelasticCalls != 1 {
		t.Fatalf("expected 1 elastic and 1 inelastic callback, got elastic=%d inelastic=%d", elasticCalls, inelasticCalls)
	}
	if expectedEnergy <= 0 || math.Abs(inelasticEnergy-expectedEnergy) > 1e-6 {
		t.Fatalf("expected %v J inelastic floor impact energy, got %v", expectedEnergy, inelasticEnergy)
	}
}

func TestSolverInelasticMultiPointManifoldUsesPeakEnergy(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	floorVol := newTestUprightObject(0, 0, 0, 100, 100, 10)
	// 6DoF box centered at (0,0,19) resting/rotating onto floor at z=0.
	obj := newTestUprightObject(0, 0, 19, 20, 20, 40)
	ent := obj.GetEntity()
	ent.SetKeepUpright(false)
	ent.SetAngularVelocity(0, -10.0, 0) // Corner at x=-10 moves downward: vpz = -wy * rx = -(-10)*(-10) = -100.
	ent.SnapshotPreSolve()

	calls := 0
	var reportedEnergy float64
	solver := newConfiguredSolver(obj, floorVol, 0, true, noopCollision, func(_ aabb.IObject, energy float64) {
		calls++
		reportedEnergy = energy
	})
	cage := solver.GetCage()
	solver.StagePrepare(1)

	floorFace := &solverParentFace{
		testFace: newTestFace([3]float64{-50, -50, 0}, [3]float64{50, -50, 0}, [3]float64{0, 50, 0}, 0, 0, 1),
		parent:   floorVol.solver,
	}
	// Two consecutive manifold slots on the same static floor parent: weaker center point first, peak edge point second.
	if !cage.addToBucket(BucketFloor, nil, floorFace, -1, 1, 0, 0, 1, 0, 0, 0, 0, ImpactInelastic) {
		t.Fatalf("expected first inelastic manifold slot")
	}
	if !cage.addToBucket(BucketFloor, nil, floorFace, -1, 1, 0, 0, 1, -10, 0, 0, 0, ImpactInelastic) {
		t.Fatalf("expected second inelastic manifold slot")
	}

	solver.StageApply()
	expectedPeak := ent.ComputeStaticNormalKineticImpactAt(0, 0, 1, -10, 0, 0)
	if calls != 1 {
		t.Fatalf("expected 1 coalesced inelastic callback across contiguous manifold points, got %d", calls)
	}
	if expectedPeak <= 0 || math.Abs(reportedEnergy-expectedPeak) > 1e-6 {
		t.Fatalf("expected peak manifold impact energy %v, got %v", expectedPeak, reportedEnergy)
	}
}

func TestSolverPipelineZeroAllocs(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	loc := newTestUprightObject(0, 0, 0, 10, 10, 10)
	obj := newTestUprightObject(0, 0, 20, 20, 20, 40)
	solver := newConfiguredSolver(obj, loc, 10.0, true, noopCollision, noopCollision)
	cage := solver.GetCage()
	floorFace := &solverParentFace{
		testFace: newTestFace([3]float64{-20, -20, 0}, [3]float64{20, -20, 0}, [3]float64{0, 20, 0}, 0, 0, 1),
		parent:   loc.solver,
	}

	session := uint64(1)
	allocs := testing.AllocsPerRun(50, func() {
		session++
		solver.StagePrepare(session)
		cage.AddFace(floorFace, nil)
		cage.Commit(nil)
		solver.StageWarmStart()
		solver.StageResolve()
		solver.StageApply()
		solver.StageResolvePosition()
		_ = solver.UpdateSleepState()
	})
	if allocs != 0 {
		t.Fatalf("expected 0 allocations per solver tick, got %v", allocs)
	}
}

func TestPenetrableCycleAndCluster(t *testing.T) {
	// Set up 3 bodies in a cyclic contact configuration along BucketWallEast
	objA := newTestUprightObject(0, 0, 20, 20, 20, 40)
	objB := newTestUprightObject(30, 0, 20, 20, 20, 40)
	objC := newTestUprightObject(60, 0, 20, 20, 20, 40)

	solverA := newConfiguredSolver(objA, nil, 0, true, noopCollision, noopCollision)
	solverB := newConfiguredSolver(objB, nil, 0, true, noopCollision, noopCollision)
	solverC := newConfiguredSolver(objC, nil, 0, true, noopCollision, noopCollision)

	cageA := solverA.GetCage()
	cageB := solverB.GetCage()
	cageC := solverC.GetCage()

	solverA.StagePrepare(1)
	solverB.StagePrepare(1)
	solverC.StagePrepare(1)

	// A -> B (with 4 manifold points to test deduplication)
	for p := 0; p < 4; p++ {
		cageA.buckets[BucketWallEast].Add(BucketWallEast, cageA, cageB, nil, -0.1, 0.1, -1, 0, 0, 20, float64(p*5), 20, 40, ImpactElastic)
	}
	// B -> C (with 4 manifold points)
	for p := 0; p < 4; p++ {
		cageB.buckets[BucketWallEast].Add(BucketWallEast, cageB, cageC, nil, -0.1, 0.1, -1, 0, 0, 50, float64(p*5), 20, 40, ImpactElastic)
	}
	// C -> A (cycle back to A!)
	for p := 0; p < 4; p++ {
		cageC.buckets[BucketWallEast].Add(BucketWallEast, cageC, cageA, nil, -0.1, 0.1, -1, 0, 0, 80, float64(p*5), 20, 40, ImpactElastic)
	}

	entryA := cageA.buckets[BucketWallEast].currPool[0]

	// Cycle detection must immediately return without hanging or blowing up stack/CPU
	done := make(chan bool, 1)
	var res bool
	go func() {
		res = entryA.Penetrable(0)
		done <- true
	}()

	select {
	case <-done:
		// Successfully terminated in time. Since it's a closed loop mutual cycle, it cannot yield freely.
		if res != false {
			t.Fatalf("expected cyclic push chain to not be freely penetrable, got %v", res)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("Penetrable timed out / hung due to cycle in graph!")
	}
}

func TestSolverStageResolvePositionResolvesActivePairOnce(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	runOrder := func(bFirst bool) (dxA, dxB float64) {
		objA := newTestUprightObject(0, 0, 20, 20, 20, 40)
		objB := newTestUprightObject(18, 0, 20, 20, 20, 40)
		sA := newConfiguredSolver(objA, nil, 0, false, noopCollision, noopCollision)
		sB := newConfiguredSolver(objB, nil, 0, false, noopCollision, noopCollision)
		cA := sA.GetCage()
		cB := sB.GetCage()

		sA.StagePrepare(1)
		sB.StagePrepare(1)
		sA.SetSolverIndex(0)
		sB.SetSolverIndex(1)

		// Mutual horizontal overlap along X with penetration = 2.02 (depth above 0.02 slop = 2.0).
		if !cA.addToBucket(BucketWallEast, cB, nil, -2.02, 2.02, -1, 0, 0, 10, 0, 20, 40, ImpactElastic) {
			t.Fatalf("expected slot on A")
		}
		if !cB.addToBucket(BucketWallWest, cA, nil, -2.02, 2.02, 1, 0, 0, 10, 0, 20, 40, ImpactElastic) {
			t.Fatalf("expected slot on B")
		}
		sA.StageApply()
		sB.StageApply()

		ax0, _, _ := objA.GetEntity().GetCenter()
		bx0, _, _ := objB.GetEntity().GetCenter()
		if bFirst {
			sB.StageResolvePosition()
			sA.StageResolvePosition()
		} else {
			sA.StageResolvePosition()
			sB.StageResolvePosition()
		}
		ax1, _, _ := objA.GetEntity().GetCenter()
		bx1, _, _ := objB.GetEntity().GetCenter()
		return ax1 - ax0, bx1 - bx0
	}

	dxA1, dxB1 := runOrder(false)
	dxA2, dxB2 := runOrder(true)

	// Equal masses with posCorrectionFactor=0.75 and depth=2.0 -> 0.75 * 2.0 * 0.5 = 0.75 per body (once, not doubled).
	if math.Abs(dxA1-(-0.75)) > 1e-6 || math.Abs(dxB1-0.75) > 1e-6 {
		t.Fatalf("expected single positional resolution (-0.75, +0.75), got (%v, %v)", dxA1, dxB1)
	}
	if math.Abs(dxA1-dxA2) > 1e-9 || math.Abs(dxB1-dxB2) > 1e-9 {
		t.Fatalf("expected order-independent StageResolvePosition: A->B (%v,%v) vs B->A (%v,%v)", dxA1, dxB1, dxA2, dxB2)
	}

	// Inactive lower-ID partner (solverIndex == -1): active higher-ID partner must resolve the pair.
	objA := newTestUprightObject(0, 0, 20, 20, 20, 40)
	objB := newTestUprightObject(18, 0, 20, 20, 20, 40)
	sA := newConfiguredSolver(objA, nil, 0, false, noopCollision, noopCollision)
	sB := newConfiguredSolver(objB, nil, 0, false, noopCollision, noopCollision)
	cA := sA.GetCage()
	cB := sB.GetCage()
	sA.StagePrepare(1)
	sB.StagePrepare(1)
	sA.SetSolverIndex(-1)
	sB.SetSolverIndex(0)
	if !cA.addToBucket(BucketWallEast, cB, nil, -2.02, 2.02, -1, 0, 0, 10, 0, 20, 40, ImpactElastic) ||
		!cB.addToBucket(BucketWallWest, cA, nil, -2.02, 2.02, 1, 0, 0, 10, 0, 20, 40, ImpactElastic) {
		t.Fatalf("expected mutual slots")
	}
	sA.StageApply()
	sB.StageApply()
	ax0, _, _ := objA.GetEntity().GetCenter()
	bx0, _, _ := objB.GetEntity().GetCenter()
	sB.StageResolvePosition()
	ax1, _, _ := objA.GetEntity().GetCenter()
	bx1, _, _ := objB.GetEntity().GetCenter()
	if math.Abs((ax1-ax0)-(-0.75)) > 1e-6 || math.Abs((bx1-bx0)-0.75) > 1e-6 {
		t.Fatalf("expected inactive-partner fallback resolution (-0.75, +0.75), got (%v, %v)", ax1-ax0, bx1-bx0)
	}
}

func TestSolverStageResolvePositionKeepUprightVsSixDoFSymmetry(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	wallObj := newTestUprightObject(50, 0, 20, 20, 100, 100)
	wallFace := &solverParentFace{
		testFace: newTestFace([3]float64{40, -50, 0}, [3]float64{40, 50, 0}, [3]float64{40, 50, 80}, -1, 0, 0),
		parent:   wallObj.solver,
	}

	// Test both entity ID orderings (player created first vs crate created first) against a depth-8 wall chain
	// (7 intermediate dynamic crates where the last touches the static wall) to verify zero depth/side asymmetry.
	runChain := func(playerFirst bool) (dxPlayer, dxCrate, vxPlayer float64) {
		var objPlayer, objCrate *testObject
		if playerFirst {
			objPlayer = newTestUprightObject(0, 0, 20, 20, 20, 40)
			objCrate = newTestUprightObject(18, 0, 20, 20, 20, 40)
		} else {
			objCrate = newTestUprightObject(18, 0, 20, 20, 20, 40)
			objPlayer = newTestUprightObject(0, 0, 20, 20, 20, 40)
		}
		objCrate.GetEntity().SetKeepUpright(false)
		objPlayer.GetEntity().SetV(80, 0, 0)

		sPlayer := newConfiguredSolver(objPlayer, nil, 0, false, noopCollision, noopCollision)
		sCrate := newConfiguredSolver(objCrate, nil, 0, false, noopCollision, noopCollision)
		cPlayer := sPlayer.GetCage()
		cCrate := sCrate.GetCage()
		sPlayer.StagePrepare(1)
		sCrate.StagePrepare(1)
		sPlayer.SetSolverIndex(0)
		sCrate.SetSolverIndex(1)

		// Build 7 downstream crates ending at static wall (chain len = 7 from crate => depth 8 from player).
		chain := make([]*Solver, 7)
		for idx := range chain {
			o := newTestUprightObject(float64(38+idx*20), 0, 20, 20, 20, 40)
			o.GetEntity().SetKeepUpright(false)
			sv := newConfiguredSolver(o, nil, 0, false, noopCollision, noopCollision)
			sv.StagePrepare(1)
			chain[idx] = sv
		}

		cPlayer.addToBucket(BucketWallEast, cCrate, nil, -2.02, 2.02, -1, 0, 0, 10, 0, 20, 40, ImpactElastic)
		cCrate.addToBucket(BucketWallWest, cPlayer, nil, -2.02, 2.02, 1, 0, 0, 10, 0, 20, 40, ImpactElastic)

		// Connect crate -> chain[0] -> ... -> chain[6] -> wall at resting skin contact (pen <= slop).
		cCrate.addToBucket(BucketWallEast, chain[0].GetCage(), nil, -0.01, 0.01, -1, 0, 0, 28, 0, 20, 40, ImpactElastic)
		for idx := 0; idx < len(chain)-1; idx++ {
			chain[idx].GetCage().addToBucket(BucketWallEast, chain[idx+1].GetCage(), nil, -0.01, 0.01, -1, 0, 0, float64(48+idx*20), 0, 20, 40, ImpactElastic)
		}
		chain[len(chain)-1].GetCage().addToBucket(BucketWallEast, nil, wallFace, -0.01, 0.01, -1, 0, 0, 168, 0, 20, 40, ImpactInelastic)

		sPlayer.StageApply()
		sCrate.StageApply()
		px0, _, _ := objPlayer.GetEntity().GetCenter()
		cx0, _, _ := objCrate.GetEntity().GetCenter()
		sPlayer.StageResolvePosition()
		sCrate.StageResolvePosition()
		px1, _, _ := objPlayer.GetEntity().GetCenter()
		cx1, _, _ := objCrate.GetEntity().GetCenter()
		vx, _, _ := objPlayer.GetEntity().GetVelocity()
		return px1 - px0, cx1 - cx0, vx
	}

	dxP1, dxC1, vx1 := runChain(true)
	dxP2, dxC2, vx2 := runChain(false)
	if math.Abs(dxP1-(-1.5)) > 1e-6 || math.Abs(dxC1) > 1e-9 || vx1 != 0 {
		t.Fatalf("player-first wall chain expected dxP=-1.5, dxC=0, vx=0; got dxP=%v dxC=%v vx=%v", dxP1, dxC1, vx1)
	}
	if math.Abs(dxP1-dxP2) > 1e-9 || math.Abs(dxC1-dxC2) > 1e-9 || vx1 != vx2 {
		t.Fatalf("expected symmetric result across ID ordering: playerFirst=(%v,%v,%v) crateFirst=(%v,%v,%v)",
			dxP1, dxC1, vx1, dxP2, dxC2, vx2)
	}

	// Verify floor-supported lower-ID crate with HasFloor()==true (prior to SetOnGround(true)) resists downward push.
	objBot := newTestUprightObject(0, 0, 10, 20, 20, 20)
	objBot.GetEntity().SetKeepUpright(false)
	objBot.GetEntity().SetOnGround(false)
	objTop := newTestUprightObject(0, 0, 38.98, 20, 20, 40)
	sBot := newConfiguredSolver(objBot, nil, 0, false, noopCollision, noopCollision)
	sTop := newConfiguredSolver(objTop, nil, 0, false, noopCollision, noopCollision)
	cBot := sBot.GetCage()
	cTop := sTop.GetCage()
	sBot.StagePrepare(1)
	sTop.StagePrepare(1)
	sBot.SetSolverIndex(0)
	sTop.SetSolverIndex(1)

	floorObj := newTestUprightObject(0, 0, -5, 200, 200, 10)
	floorFace := &solverParentFace{
		testFace: newTestFace([3]float64{-100, -100, 0}, [3]float64{100, -100, 0}, [3]float64{0, 100, 0}, 0, 0, 1),
		parent:   floorObj.solver,
	}
	cBot.AddFace(floorFace, nil)
	cBot.Commit(nil)
	if !cBot.HasFloor() {
		t.Fatalf("expected lower-ID crate to have HasFloor()==true from floor face")
	}
	cBot.addToBucket(BucketCeiling, cTop, nil, -1.02, 1.02, 0, 0, -1, 0, 0, 20, 58.98, ImpactElastic)
	cTop.addToBucket(BucketFloor, cBot, nil, -1.02, 1.02, 0, 0, 1, 0, 0, 20, 20, ImpactElastic)
	sBot.StageApply()
	sTop.StageApply()

	_, _, bz0 := objBot.GetEntity().GetCenter()
	_, _, tz0 := objTop.GetEntity().GetCenter()
	sBot.StageResolvePosition()
	sTop.StageResolvePosition()
	_, _, bz1 := objBot.GetEntity().GetCenter()
	_, _, tz1 := objTop.GetEntity().GetCenter()
	if math.Abs(bz1-bz0) > 1e-9 || math.Abs((tz1-tz0)-0.75) > 1e-6 {
		t.Fatalf("expected floor-supported lower-ID crate dz=0 and top dz=+0.75, got botDz=%v topDz=%v", bz1-bz0, tz1-tz0)
	}
}

func TestCageTouchPartnersGrowsBeyondEight(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	rider := newTestUprightObject(0, 0, 20, 20, 20, 40)
	sRider := newConfiguredSolver(rider, nil, 0, false, noopCollision, noopCollision)
	cRider := sRider.GetCage()
	sRider.StagePrepare(1)

	const count = 12
	notifyCounts := make([]int, count)
	platforms := make([]*Cage, count)
	for i := range count {
		pObj := newTestUprightObject(float64(i*25), 0, 0, 20, 20, 20)
		pObj.GetEntity().SetKinematic(true)
		idx := i
		ps := newConfiguredSolver(pObj, nil, 0, false, func(other aabb.IObject, _ float64) {
			if other == rider {
				notifyCounts[idx]++
			}
		}, noopCollision)
		ps.StagePrepare(1)
		platforms[i] = ps.GetCage()
		cRider.addTouchPartner(platforms[i])
	}
	// Adding a duplicate partner must not append a duplicate entry.
	cRider.addTouchPartner(platforms[0])

	if cRider.TouchPartnersLen() != count {
		t.Fatalf("expected %d unique touch partners, got %d", count, cRider.TouchPartnersLen())
	}
	for i := range count {
		if cRider.TouchPartnerAt(i) != platforms[i] {
			t.Fatalf("unexpected partner at %d", i)
		}
	}

	sRider.StageApply()
	for i := range count {
		if notifyCounts[i] != 1 {
			t.Fatalf("expected 1 touch notification on platform %d, got %d", i, notifyCounts[i])
		}
	}

	// Subsequent steps reuse the grown backing slice with zero allocations.
	session := uint64(2)
	allocs := testing.AllocsPerRun(20, func() {
		session++
		sRider.StagePrepare(session)
		for i := range count {
			cRider.addTouchPartner(platforms[i])
		}
	})
	if allocs != 0 {
		t.Fatalf("expected 0 allocations reusing grown touchPartners, got %.2f", allocs)
	}
}

func TestCoordinatorWakeIslandExpandsWakeQueueAndRunningBeyondCommonCap(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	const total = 12
	const initialCap = 4
	coord := NewCoordinator(6, initialCap, func(*Cage, WakeRunningFn) {}, func(*Cage) {})

	solvers := make([]*Solver, total)
	for i := range total {
		s, _ := newDynamicCoordinatorSolver(float64(i*25), 0, 20, 20, 20, 40, true)
		s.StagePrepare(1)
		s.EnterSleep()
		solvers[i] = s
	}

	// Chain solvers 0..5 through contact slots and 5..11 through joints, exceeding initialCap=4.
	for i := 0; i < 5; i++ {
		cA := solvers[i].GetCage()
		cB := solvers[i+1].GetCage()
		cA.addToBucket(BucketWallEast, cB, nil, -0.1, 0.1, -1, 0, 0, float64(i*25+10), 0, 20, 40, ImpactElastic)
	}
	for i := 5; i < total-1; i++ {
		coord.AddJoint(NewJointConstraint(solvers[i], solvers[i+1], 10, 0, 0, -10, 0, 0, aabb.NewQuaternionIdentity(), 1.2, 6.0))
	}

	coord.session = 2
	coord.wakeIsland(solvers[0], true)

	for i := range total {
		if solvers[i].IsSleeping() {
			t.Fatalf("expected solver %d to be woken beyond initial commonCap=%d", i, initialCap)
		}
		if solvers[i].GetSolverIndex() < 0 {
			t.Fatalf("expected woken solver %d to be indexed in running", i)
		}
	}
	if coord.RunningLen() != total {
		t.Fatalf("expected RunningLen=%d after expanding wakeQueue/running, got %d", total, coord.RunningLen())
	}
}
