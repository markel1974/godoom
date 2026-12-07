package collisions

import (
	"math"
	"testing"

	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

func runPileSimulation(t *testing.T, fps uint64, nBoxes int, cols int, wallHalf float64, wakeOnBroadphase bool) {
	t.Helper()
	rigid_body.SetFps(fps)
	defer rigid_body.SetFps(120)

	floorSolver := NewSolver(false, 0.0, 0.0, 0.2, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 0.0)
	floorObj := &testObject{solver: floorSolver, ent: floorSolver.GetEntity(), box: aabb.NewAABB()}
	floorObj.ent.Rebuild(-500, -500, -50, 1000, 1000, 50)
	floorObj.ent.SetKeepUpright(true)
	floorObj.ent.LockUpright()
	floorObj.ent.SetKinematic(true)
	_ = floorSolver.Setup(floorObj)
	staticFaces := []IFace{
		&solverParentFace{testFace: newTestFace([3]float64{-250, -250, 0}, [3]float64{250, -250, 0}, [3]float64{250, 250, 0}, 0, 0, 1), parent: floorObj.solver},
		&solverParentFace{testFace: newTestFace([3]float64{-250, -250, 0}, [3]float64{250, 250, 0}, [3]float64{-250, 250, 0}, 0, 0, 1), parent: floorObj.solver},
		// Confining walls to force a realistic multi-layer heap/mound.
		&solverParentFace{testFace: newTestFace([3]float64{wallHalf, -250, 0}, [3]float64{wallHalf, -250, 300}, [3]float64{wallHalf, 250, 300}, -1, 0, 0), parent: floorObj.solver},
		&solverParentFace{testFace: newTestFace([3]float64{wallHalf, -250, 0}, [3]float64{wallHalf, 250, 300}, [3]float64{wallHalf, 250, 0}, -1, 0, 0), parent: floorObj.solver},
		&solverParentFace{testFace: newTestFace([3]float64{-wallHalf, -250, 0}, [3]float64{-wallHalf, 250, 300}, [3]float64{-wallHalf, -250, 300}, 1, 0, 0), parent: floorObj.solver},
		&solverParentFace{testFace: newTestFace([3]float64{-wallHalf, -250, 0}, [3]float64{-wallHalf, 250, 0}, [3]float64{-wallHalf, 250, 300}, 1, 0, 0), parent: floorObj.solver},
		&solverParentFace{testFace: newTestFace([3]float64{-250, wallHalf, 0}, [3]float64{250, wallHalf, 300}, [3]float64{-250, wallHalf, 300}, 0, -1, 0), parent: floorObj.solver},
		&solverParentFace{testFace: newTestFace([3]float64{-250, wallHalf, 0}, [3]float64{250, wallHalf, 0}, [3]float64{250, wallHalf, 300}, 0, -1, 0), parent: floorObj.solver},
		&solverParentFace{testFace: newTestFace([3]float64{-250, -wallHalf, 0}, [3]float64{-250, -wallHalf, 300}, [3]float64{250, -wallHalf, 300}, 0, 1, 0), parent: floorObj.solver},
		&solverParentFace{testFace: newTestFace([3]float64{-250, -wallHalf, 0}, [3]float64{250, -wallHalf, 300}, [3]float64{250, -wallHalf, 0}, 0, 1, 0), parent: floorObj.solver},
	}

	perLayer := cols * cols
	spanStart := -float64(cols-1) * 10.5
	solvers := make([]*Solver, nBoxes)
	faces := make([]IFace, nBoxes)
	for i := range nBoxes {
		layer := i / perLayer
		slot := i % perLayer
		row := slot / cols
		col := slot % cols
		x := spanStart + float64(col)*21.0 + math.Sin(float64(i)*1.7)*2.5
		y := spanStart + float64(row)*21.0 + math.Cos(float64(i)*2.3)*2.5
		z := 6.0 + float64(layer)*11.0
		// Doom 3 medikit parameters: mass=30, restitution=0, friction=0.2, gForce=490, maxStep=0
		s := NewSolver(true, 30.0, 0.0, 0.2, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 490.0)
		ent := s.GetEntity()
		ent.Rebuild(x-8, y-6, z-4, 16, 12, 8)
		s.SetMaxStep(0.0)
		ent.SetKeepUpright(false)
		ent.SetRotationEuler(float64(i%5)*0.19, float64((i+2)%5)*0.17, float64(i)*0.55)
		_ = s.Setup(&testObject{solver: s, ent: ent, box: aabb.NewAABB()})
		s.SetCanSleep(true)
		s.SetElasticCollision(noopCollision)
		s.SetInelasticCollision(noopCollision)
		solvers[i] = s
		faces[i] = &solverParentFace{
			testFace: newTestFace([3]float64{-8, -6, -4}, [3]float64{8, -6, -4}, [3]float64{0, 6, -4}, 0, 0, 1),
			parent:   s,
		}
	}

	queryFn := func(cage *Cage, wake WakeRunningFn) {
		for _, sf := range staticFaces {
			cage.AddFace(sf, nil)
		}
		cage.StaticFacesCachePending(cage.GetAABB())
		cage.Commit(nil)

		la := cage.GetAABB()
		lMinX, lMinY, lMinZ, lMaxX, lMaxY, lMaxZ := la.GetMinMax()
		for j := range nBoxes {
			rCage := solvers[j].GetCage()
			wasSleep := solvers[j].IsSleeping()
			if !cage.DynamicFacesCanAcquire(rCage) {
				continue
			}
			ra := rCage.GetAABB()
			rMinX, rMinY, rMinZ, rMaxX, rMaxY, rMaxZ := ra.GetMinMax()
			if lMaxX < rMinX || lMinX > rMaxX || lMaxY < rMinY || lMinY > rMaxY || lMaxZ < rMinZ || lMinZ > rMaxZ {
				continue
			}
			if !wakeOnBroadphase {
				cage.AddFace(faces[j], faces[0])
				if wasSleep {
					if !cage.DynamicFacesWillHit(rCage) {
						cage.DynamicFacesDiscardPending()
						continue
					}
					if cage.DynamicFacesShouldWake(rCage) {
						wake(solvers[j])
					}
				}
				cage.Commit(rCage)
				continue
			}
			// Reproduce broadphase-wake behavior for comparison.
			_, dx, dy, dz := cage.TranslateCage(0, rCage)
			zEnt := cage.Translate(1, faces[j], dx, dy, dz)
			za := zEnt.GetAABB()
			zMinX, zMinY, zMinZ, zMaxX, zMaxY, zMaxZ := za.GetMinMax()
			if !(zMaxX < -8 || zMinX > 8 || zMaxY < -6 || zMinY > 6 || zMaxZ < -4 || zMinZ > 4) {
				if wasSleep {
					wake(solvers[j])
				}
				cage.AddFace(faces[j], faces[0])
				cage.Commit(rCage)
			}
		}
	}
	clampFn := func(cage *Cage) {
		solver := cage.GetSolver()
		ox, oy, oz, odx, ody, odz, otx, oty, otz, lAABB := cage.StaticFacesBeginClamp()
		solver.ClampCachedStaticFaces(lAABB)
		solver.StaticFaceFlushClamp(lAABB)
		cage.StaticFacesEndClamp(ox, oy, oz, odx, ody, odz, otx, oty, otz)
		cage.StaticFacesCommitClamp()
	}

	coord := NewCoordinator(10, nBoxes+16, queryFn, clampFn)
	maxSteps := int(fps) * 8
	if fps == 120 {
		maxSteps = int(fps) * 6
	}
	for step := 0; step < maxSteps; step++ {
		coord.Reset()
		for _, s := range solvers {
			coord.Stage(s)
		}
		coord.Step()
	}

	awake := 0
	for idx, s := range solvers {
		ent := s.GetEntity()
		cx, cy, cz := ent.GetCenter()
		if math.IsNaN(cx) || math.IsNaN(cy) || math.IsNaN(cz) {
			t.Fatalf("box %d produced NaN center: (%v,%v,%v)", idx, cx, cy, cz)
		}
		if cz < 3.5 {
			t.Fatalf("box %d sunk below floor: cz=%.4f", idx, cz)
		}
		if !s.IsSleeping() {
			awake++
		}
	}
	if awake != 0 {
		t.Fatalf("expected all %d 6-DoF boxes to settle and sleep within %d steps, still awake=%d (running=%d)",
			nBoxes, maxSteps, awake, coord.RunningLen())
	}

	// Dropping a fast striker into the settled mound must wake the struck local cluster cleanly.
	topIdx := nBoxes - 1
	tx, ty, tz := solvers[topIdx].GetEntity().GetCenter()
	striker := NewSolver(true, 30.0, 0.0, 0.2, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 490.0)
	sEnt := striker.GetEntity()
	sEnt.Rebuild(tx-8, ty-6, tz+14.0, 16, 12, 8)
	sEnt.SetKeepUpright(false)
	sEnt.SetV(0, 0, -150)
	_ = striker.Setup(&testObject{solver: striker, ent: sEnt, box: aabb.NewAABB()})
	striker.SetCanSleep(true)
	striker.SetElasticCollision(noopCollision)
	striker.SetInelasticCollision(noopCollision)
	sFace := &solverParentFace{
		testFace: newTestFace([3]float64{-8, -6, -4}, [3]float64{8, -6, -4}, [3]float64{0, 6, -4}, 0, 0, 1),
		parent:   striker,
	}
	solvers = append(solvers, striker)
	faces = append(faces, sFace)
	nBoxes++
	strikerSteps := max(int(fps)/4, 1)
	for step := 0; step < strikerSteps; step++ {
		coord.Reset()
		for _, s := range solvers {
			coord.Stage(s)
		}
		coord.Step()
	}
	wokenCount := 0
	for i := 0; i < nBoxes-1; i++ {
		if !solvers[i].IsSleeping() {
			wokenCount++
		}
	}
	if wokenCount == 0 {
		t.Fatalf("expected striker impact to wake at least the struck pile box")
	}
}

func TestDynamicSixDoFPileSleepIslandParallelEquivalence(t *testing.T) {
	rigid_body.SetFps(120)
	defer rigid_body.SetFps(120)

	// Build the same pile once and snapshot its settled state, then rerun the identical simulation
	// with island-parallel sweeps forced on and compare final states.
	// The scene uses several widely separated piles so union-find produces multiple islands and
	// the parallel sweep path is genuinely exercised.
	runOnce := func(forceParallel bool) []float64 {
		const groups = 3
		const perGroup = 100
		const cols = 5
		const nBoxes = groups * perGroup
		floorSolver := NewSolver(false, 0.0, 0.0, 0.2, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 0.0)
		floorObj := &testObject{solver: floorSolver, ent: floorSolver.GetEntity(), box: aabb.NewAABB()}
		floorObj.ent.Rebuild(-500, -500, -50, 1000, 1000, 50)
		floorObj.ent.SetKeepUpright(true)
		floorObj.ent.LockUpright()
		floorObj.ent.SetKinematic(true)
		_ = floorSolver.Setup(floorObj)
		staticFaces := []IFace{
			&solverParentFace{testFace: newTestFace([3]float64{-250, -250, 0}, [3]float64{250, -250, 0}, [3]float64{250, 250, 0}, 0, 0, 1), parent: floorObj.solver},
			&solverParentFace{testFace: newTestFace([3]float64{-250, -250, 0}, [3]float64{250, 250, 0}, [3]float64{-250, 250, 0}, 0, 0, 1), parent: floorObj.solver},
			&solverParentFace{testFace: newTestFace([3]float64{120, -250, 0}, [3]float64{120, -250, 300}, [3]float64{120, 250, 300}, -1, 0, 0), parent: floorObj.solver},
			&solverParentFace{testFace: newTestFace([3]float64{-120, -250, 0}, [3]float64{-120, 250, 300}, [3]float64{-120, -250, 300}, 1, 0, 0), parent: floorObj.solver},
			&solverParentFace{testFace: newTestFace([3]float64{-250, 120, 0}, [3]float64{250, 120, 300}, [3]float64{-250, 120, 300}, 0, -1, 0), parent: floorObj.solver},
			&solverParentFace{testFace: newTestFace([3]float64{-250, -120, 0}, [3]float64{-250, -120, 300}, [3]float64{250, -120, 300}, 0, 1, 0), parent: floorObj.solver},
		}

		perLayer := cols * cols
		spanStart := -float64(cols-1) * 10.5
		solvers := make([]*Solver, nBoxes)
		faces := make([]IFace, nBoxes)
		for i := range nBoxes {
			group := i / perGroup
			local := i % perGroup
			layer := local / perLayer
			slot := local % perLayer
			row := slot / cols
			col := slot % cols
			groupCX := float64(group) * 300.0
			groupCY := float64(group%2) * 200.0
			x := groupCX + spanStart + float64(col)*21.0 + math.Sin(float64(i)*1.7)*2.5
			y := groupCY + spanStart + float64(row)*21.0 + math.Cos(float64(i)*2.3)*2.5
			z := 6.0 + float64(layer)*11.0
			s := NewSolver(true, 30.0, 0.0, 0.2, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 490.0)
			ent := s.GetEntity()
			ent.Rebuild(x-8, y-6, z-4, 16, 12, 8)
			s.SetMaxStep(0.0)
			ent.SetKeepUpright(false)
			ent.SetRotationEuler(float64(i%5)*0.19, float64((i+2)%5)*0.17, float64(i)*0.55)
			_ = s.Setup(&testObject{solver: s, ent: ent, box: aabb.NewAABB()})
			s.SetCanSleep(true)
			s.SetElasticCollision(noopCollision)
			s.SetInelasticCollision(noopCollision)
			solvers[i] = s
			faces[i] = &solverParentFace{
				testFace: newTestFace([3]float64{-8, -6, -4}, [3]float64{8, -6, -4}, [3]float64{0, 6, -4}, 0, 0, 1),
				parent:   s,
			}
		}

		queryFn := func(cage *Cage, wake WakeRunningFn) {
			for _, sf := range staticFaces {
				cage.AddFace(sf, nil)
			}
			cage.StaticFacesCachePending(cage.GetAABB())
			cage.Commit(nil)

			la := cage.GetAABB()
			lMinX, lMinY, lMinZ, lMaxX, lMaxY, lMaxZ := la.GetMinMax()
			for j := range nBoxes {
				rCage := solvers[j].GetCage()
				wasSleep := solvers[j].IsSleeping()
				if !cage.DynamicFacesCanAcquire(rCage) {
					continue
				}
				ra := rCage.GetAABB()
				rMinX, rMinY, rMinZ, rMaxX, rMaxY, rMaxZ := ra.GetMinMax()
				if lMaxX < rMinX || lMinX > rMaxX || lMaxY < rMinY || lMinY > rMaxY || lMaxZ < rMinZ || lMinZ > rMaxZ {
					continue
				}
				cage.AddFace(faces[j], faces[0])
				if wasSleep {
					if !cage.DynamicFacesWillHit(rCage) {
						cage.DynamicFacesDiscardPending()
						continue
					}
					if cage.DynamicFacesShouldWake(rCage) {
						wake(solvers[j])
					}
				}
				cage.Commit(rCage)
			}
		}
		clampFn := func(cage *Cage) {
			solver := cage.GetSolver()
			ox, oy, oz, odx, ody, odz, otx, oty, otz, lAABB := cage.StaticFacesBeginClamp()
			solver.ClampCachedStaticFaces(lAABB)
			solver.StaticFaceFlushClamp(lAABB)
			cage.StaticFacesEndClamp(ox, oy, oz, odx, ody, odz, otx, oty, otz)
			cage.StaticFacesCommitClamp()
		}

		coord := NewCoordinator(10, nBoxes+16, queryFn, clampFn)
		coord.SetParallelAcquire(true)
		coord.SetPGSParallelMode(forceParallel)
		for step := 0; step < 120*6; step++ {
			coord.Reset()
			for _, s := range solvers {
				coord.Stage(s)
			}
			coord.Step()
		}
		out := make([]float64, 0, len(solvers)*3)
		for _, s := range solvers {
			ent := s.GetEntity()
			cx, cy, cz := ent.BoundingBox.GetCenter()
			out = append(out, cx, cy, cz)
		}
		return out
	}

	// Snapshot the sequential baseline (forced sequential sweeps).
	base := runOnce(false)
	par := runOnce(true)
	if len(base) != len(par) {
		t.Fatalf("state length mismatch: base=%d par=%d", len(base), len(par))
	}
	worst := 0.0
	for i := range base {
		d := math.Abs(base[i] - par[i])
		if d > worst {
			worst = d
		}
	}
	if worst > 1e-9 {
		t.Fatalf("island-parallel sweeps diverge from sequential: worst delta=%g (base len=%d)", worst, len(base))
	}
}

func TestDynamicSixDoFPileSleep(t *testing.T) {
	t.Run("100_tight_pit_120hz", func(t *testing.T) {
		runPileSimulation(t, 120, 100, 5, 60.0, false)
	})
	t.Run("500_room_pile_120hz", func(t *testing.T) {
		runPileSimulation(t, 120, 500, 10, 120.0, false)
	})
	t.Run("100_tight_pit_60hz", func(t *testing.T) {
		runPileSimulation(t, 60, 100, 5, 60.0, false)
	})
	t.Run("500_room_pile_60hz", func(t *testing.T) {
		runPileSimulation(t, 60, 500, 10, 120.0, false)
	})
}

// TestDynamicJointedPileIslandParallelEquivalence forces the island-parallel PGS path on a scene
// that contains both a contact pile and a ball-socket jointed chain, so jointsLen differs from
// runningLen and the joint runners must traverse c.joints directly (not via sweepOrder). The joint
// runners historically indexed c.joints[c.sweepOrder[i]], which is OOB / mis-mapped whenever the
// joint count and the running-solver count diverge; this test pins that fix down.
func TestDynamicJointedPileIslandParallelEquivalence(t *testing.T) {
	rigid_body.SetFps(120)
	defer rigid_body.SetFps(120)

	// Build the scene once per mode and snapshot final centers. runOnce(forceParallel) returns the
	// concatenated centers of every dynamic body so a parallel-vs-sequential delta can be measured.
	runOnce := func(forceParallel bool) []float64 {
		const cols = 5
		const perLayer = cols * cols
		const layers = 4
		const nBoxes = perLayer * layers
		const nChain = 6

		// Static floor with confining walls (same footprint as the pile test).
		floorSolver := NewSolver(false, 0.0, 0.0, 0.2, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 0.0)
		floorObj := &testObject{solver: floorSolver, ent: floorSolver.GetEntity(), box: aabb.NewAABB()}
		floorObj.ent.Rebuild(-500, -500, -50, 1000, 1000, 50)
		floorObj.ent.SetKeepUpright(true)
		floorObj.ent.LockUpright()
		floorObj.ent.SetKinematic(true)
		_ = floorSolver.Setup(floorObj)
		const wallHalf = 120.0
		staticFaces := []IFace{
			&solverParentFace{testFace: newTestFace([3]float64{-250, -250, 0}, [3]float64{250, -250, 0}, [3]float64{250, 250, 0}, 0, 0, 1), parent: floorObj.solver},
			&solverParentFace{testFace: newTestFace([3]float64{-250, -250, 0}, [3]float64{250, 250, 0}, [3]float64{-250, 250, 0}, 0, 0, 1), parent: floorObj.solver},
			&solverParentFace{testFace: newTestFace([3]float64{wallHalf, -250, 0}, [3]float64{wallHalf, -250, 300}, [3]float64{wallHalf, 250, 300}, -1, 0, 0), parent: floorObj.solver},
			&solverParentFace{testFace: newTestFace([3]float64{wallHalf, -250, 0}, [3]float64{wallHalf, 250, 300}, [3]float64{wallHalf, 250, 0}, -1, 0, 0), parent: floorObj.solver},
			&solverParentFace{testFace: newTestFace([3]float64{-wallHalf, -250, 0}, [3]float64{-wallHalf, 250, 300}, [3]float64{-wallHalf, -250, 300}, 1, 0, 0), parent: floorObj.solver},
			&solverParentFace{testFace: newTestFace([3]float64{-wallHalf, -250, 0}, [3]float64{-wallHalf, 250, 0}, [3]float64{-wallHalf, 250, 300}, 1, 0, 0), parent: floorObj.solver},
			&solverParentFace{testFace: newTestFace([3]float64{-250, wallHalf, 0}, [3]float64{250, wallHalf, 300}, [3]float64{-250, wallHalf, 300}, 0, -1, 0), parent: floorObj.solver},
			&solverParentFace{testFace: newTestFace([3]float64{-250, wallHalf, 0}, [3]float64{250, wallHalf, 0}, [3]float64{250, wallHalf, 300}, 0, -1, 0), parent: floorObj.solver},
			&solverParentFace{testFace: newTestFace([3]float64{-250, -wallHalf, 0}, [3]float64{-250, -wallHalf, 300}, [3]float64{250, -wallHalf, 300}, 0, 1, 0), parent: floorObj.solver},
			&solverParentFace{testFace: newTestFace([3]float64{-250, -wallHalf, 0}, [3]float64{250, -wallHalf, 0}, [3]float64{250, -wallHalf, 300}, 0, 1, 0), parent: floorObj.solver},
		}

		// Contact pile on the left half of the floor.
		solvers := make([]*Solver, 0, nBoxes+nChain)
		faces := make([]IFace, 0, nBoxes+nChain)
		spanStart := -float64(cols-1) * 10.5
		for i := range nBoxes {
			layer := i / perLayer
			slot := i % perLayer
			row := slot / cols
			col := slot % cols
			x := spanStart + float64(col)*21.0 + math.Sin(float64(i)*1.7)*2.5 - 40.0
			y := spanStart + float64(row)*21.0 + math.Cos(float64(i)*2.3)*2.5
			z := 6.0 + float64(layer)*11.0
			s := NewSolver(true, 30.0, 0.0, 0.2, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 490.0)
			ent := s.GetEntity()
			ent.Rebuild(x-8, y-6, z-4, 16, 12, 8)
			s.SetMaxStep(0.0)
			ent.SetKeepUpright(false)
			ent.SetRotationEuler(float64(i%5)*0.19, float64((i+2)%5)*0.17, float64(i)*0.55)
			_ = s.Setup(&testObject{solver: s, ent: ent, box: aabb.NewAABB()})
			s.SetCanSleep(true)
			s.SetElasticCollision(noopCollision)
			s.SetInelasticCollision(noopCollision)
			solvers = append(solvers, s)
			faces = append(faces, &solverParentFace{
				testFace: newTestFace([3]float64{-8, -6, -4}, [3]float64{8, -6, -4}, [3]float64{0, 6, -4}, 0, 0, 1),
				parent:   s,
			})
		}

		// Ball-socket chain on the right half of the floor: each body joined to the previous one.
		// The chain is a set of joint islands disjoint from the contact pile islands, and the chain
		// length (nChain joints) deliberately differs from the running-solver count.
		const chainBaseX = 60.0
		const chainBaseY = 0.0
		const linkLen = 20.0
		var chainSolvers []*Solver
		for i := range nChain {
			x := chainBaseX
			y := chainBaseY + float64(i)*linkLen
			z := 10.0
			s := NewSolver(true, 20.0, 0.0, 0.5, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 490.0)
			ent := s.GetEntity()
			ent.Rebuild(x-8, y-6, z-4, 16, 12, 8)
			s.SetMaxStep(0.0)
			ent.SetKeepUpright(false)
			_ = s.Setup(&testObject{solver: s, ent: ent, box: aabb.NewAABB()})
			s.SetCanSleep(true)
			s.SetElasticCollision(noopCollision)
			s.SetInelasticCollision(noopCollision)
			solvers = append(solvers, s)
			chainSolvers = append(chainSolvers, s)
			faces = append(faces, &solverParentFace{
				testFace: newTestFace([3]float64{-8, -6, -4}, [3]float64{8, -6, -4}, [3]float64{0, 6, -4}, 0, 0, 1),
				parent:   s,
			})
		}
		// Kick the chain tip so the joints do real work during the sweep.
		tip := chainSolvers[nChain-1].GetEntity()
		tip.SetV(180.0, 0.0, 60.0)
		tip.SetAngularVelocity(0.0, 12.0, 0.0)
		tip.WakeUp()

		queryFn := func(cage *Cage, wake WakeRunningFn) {
			for _, sf := range staticFaces {
				cage.AddFace(sf, nil)
			}
			cage.StaticFacesCachePending(cage.GetAABB())
			cage.Commit(nil)

			la := cage.GetAABB()
			lMinX, lMinY, lMinZ, lMaxX, lMaxY, lMaxZ := la.GetMinMax()
			for j := range solvers {
				rCage := solvers[j].GetCage()
				wasSleep := solvers[j].IsSleeping()
				if !cage.DynamicFacesCanAcquire(rCage) {
					continue
				}
				ra := rCage.GetAABB()
				rMinX, rMinY, rMinZ, rMaxX, rMaxY, rMaxZ := ra.GetMinMax()
				if lMaxX < rMinX || lMinX > rMaxX || lMaxY < rMinY || lMinY > rMaxY || lMaxZ < rMinZ || lMinZ > rMaxZ {
					continue
				}
				cage.AddFace(faces[j], faces[0])
				if wasSleep {
					if !cage.DynamicFacesWillHit(rCage) {
						cage.DynamicFacesDiscardPending()
						continue
					}
					if cage.DynamicFacesShouldWake(rCage) {
						wake(solvers[j])
					}
				}
				cage.Commit(rCage)
			}
		}
		clampFn := func(cage *Cage) {
			solver := cage.GetSolver()
			ox, oy, oz, odx, ody, odz, otx, oty, otz, lAABB := cage.StaticFacesBeginClamp()
			solver.ClampCachedStaticFaces(lAABB)
			solver.StaticFaceFlushClamp(lAABB)
			cage.StaticFacesEndClamp(ox, oy, oz, odx, ody, odz, otx, oty, otz)
			cage.StaticFacesCommitClamp()
		}

		coord := NewCoordinator(10, nBoxes+nChain+16, queryFn, clampFn)
		coord.SetParallelAcquire(true)
		coord.SetPGSParallelMode(forceParallel)

		// Register the ball-socket chain joints (nChain-1 joints for nChain bodies).
		for i := 1; i < nChain; i++ {
			a := chainSolvers[i-1].GetEntity()
			b := chainSolvers[i].GetEntity()
			_, _, az := a.GetCenter()
			_, _, bz := b.GetCenter()
			// Anchor at the midpoint between the two body centers on the z axis.
			jc := NewJointConstraint(
				chainSolvers[i-1], chainSolvers[i],
				0, 0, linkLen*0.5,
				0, 0, -linkLen*0.5,
				aabb.NewQuaternionIdentity(),
				0.90, 6.0,
			)
			_ = az
			_ = bz
			coord.AddJoint(jc)
		}

		for step := 0; step < 120*6; step++ {
			coord.Reset()
			for _, s := range solvers {
				coord.Stage(s)
			}
			coord.Step()
		}

		out := make([]float64, 0, len(solvers)*3)
		for _, s := range solvers {
			ent := s.GetEntity()
			cx, cy, cz := ent.BoundingBox.GetCenter()
			out = append(out, cx, cy, cz)
		}
		return out
	}

	base := runOnce(false)
	par := runOnce(true)
	if len(base) != len(par) {
		t.Fatalf("state length mismatch: base=%d par=%d", len(base), len(par))
	}
	worst := 0.0
	for i := range base {
		d := math.Abs(base[i] - par[i])
		if d > worst {
			worst = d
		}
	}
	if worst > 1e-9 {
		t.Fatalf("jointed island-parallel sweeps diverge from sequential: worst delta=%g (len=%d)", worst, len(base))
	}
}

func TestWillHitDynamicNonWakingZeroAlloc(t *testing.T) {
	rigid_body.SetFps(120)
	defer rigid_body.SetFps(120)

	// Two diagonal OBBs whose inflated world AABBs overlap without any true narrow-phase OBB contact.
	sA := NewSolver(true, 30.0, 0.0, 0.2, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 490.0)
	eA := sA.GetEntity()
	eA.Rebuild(-8, -6, 0, 16, 12, 8)
	eA.SetKeepUpright(false)
	eA.SetRotationEuler(0, 0, 0.785)
	_ = sA.Setup(&testObject{solver: sA, ent: eA, box: aabb.NewAABB()})

	sB := NewSolver(true, 30.0, 0.0, 0.2, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 490.0)
	eB := sB.GetEntity()
	eB.Rebuild(10.5, 10.5, 0, 16, 12, 8)
	eB.SetKeepUpright(false)
	eB.SetRotationEuler(0, 0, 0.785)
	eB.SetOnGround(true)
	_ = sB.Setup(&testObject{solver: sB, ent: eB, box: aabb.NewAABB()})
	sB.EnterSleep()

	cA := sA.GetCage()
	cB := sB.GetCage()
	fB := newTestFace([3]float64{-8, -6, -4}, [3]float64{8, -6, -4}, [3]float64{0, 6, -4}, 0, 0, 1)
	fA := newTestFace([3]float64{-8, -6, -4}, [3]float64{8, -6, -4}, [3]float64{0, 6, -4}, 0, 0, 1)

	cA.Rebuild(0, 1)
	cA.AddFace(fB, fA)
	if cA.DynamicFacesWillHit(cB) {
		t.Fatalf("expected diagonal near-miss OBBs not to report DynamicFacesWillHit")
	}
	cA.DynamicFacesDiscardPending()
	if !sB.IsSleeping() {
		t.Fatalf("expected non-contacting sleeping neighbor to stay asleep")
	}

	allocs := testing.AllocsPerRun(200, func() {
		cA.AddFace(fB, fA)
		if cA.DynamicFacesWillHit(cB) {
			_ = cA.DynamicFacesShouldWake(cB)
		}
		cA.DynamicFacesDiscardPending()
	})
	if allocs != 0 {
		t.Fatalf("expected 0 heap allocs in DynamicFacesWillHit/DynamicFacesDiscardPending, got %v", allocs)
	}
}
