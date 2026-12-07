package collisions

import (
	"math"
	"testing"

	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

// buildJointedPileBenchScene assembles a deterministic scene that exercises the island-parallel
// PGS path: a contact pile whose bodies form many disjoint contact islands, plus a ball-socket
// chain that forms separate joint islands. The chain joint count deliberately differs from the
// running-solver count so the joint-runner indexing path is stress-tested.
//
// It returns the coordinator (already staged-ready), the dynamic solvers, and the query/clamp
// callbacks, mirroring the equivalence test scene.
func buildJointedPileBenchScene(forceParallel bool, coordCap int) (*Coordinator, []*Solver, QueryContactsFn, ClampStaticFn) {
	const cols = 5
	const perLayer = cols * cols
	const layers = 4
	const nBoxes = perLayer * layers
	const nChain = 6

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

	queryFn := func(cage *Cage, wake WakeRunningFn) {
		for _, sf := range staticFaces {
			cage.AddFace(sf, nil)
		}
		cage.StaticFacesCachePending(cage.GetAABB())
		cage.Commit(nil)

		for j := range solvers {
			rCage := solvers[j].GetCage()
			wasSleep := solvers[j].IsSleeping()
			if !cage.DynamicFacesCanAcquire(rCage) {
				continue
			}
			la := cage.GetAABB()
			lMinX, lMinY, lMinZ, lMaxX, lMaxY, lMaxZ := la.GetMinMax()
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
		solver.StaticFaceClampCached(lAABB)
		solver.StaticFaceClampFlush(lAABB)
		cage.StaticFacesClampEnd(ox, oy, oz, odx, ody, odz, otx, oty, otz)
		cage.StaticFacesCommitClamp()
	}

	coord := NewCoordinator(10, coordCap, queryFn, clampFn)
	coord.SetParallelAcquire(true)
	coord.SetPGSParallelMode(forceParallel)

	for i := 1; i < nChain; i++ {
		a := chainSolvers[i-1].GetEntity()
		b := chainSolvers[i].GetEntity()
		jc := NewJointConstraint(
			chainSolvers[i-1], chainSolvers[i],
			0, 0, linkLen*0.5,
			0, 0, -linkLen*0.5,
			aabb.NewQuaternionIdentity(),
			0.90, 6.0,
		)
		_ = a
		_ = b
		coord.AddJoint(jc)
	}
	return coord, solvers, queryFn, clampFn
}

// TestIslandParallelStepZeroAlloc verifies that the island-parallel PGS path (buildSolverIslands +
// dispatchSweeps over a jointed contact scene) produces zero heap allocations per step once the
// coordinator buffers and worker pools are warmed up. This pins the zero-alloc guarantee that the
// parallel sweep design must hold.
func TestIslandParallelStepZeroAlloc(t *testing.T) {
	rigid_body.SetFps(120)
	defer rigid_body.SetFps(120)

	coord, solvers, _, _ := buildJointedPileBenchScene(true, 256)

	// Warm up: several steps so sweepOrder/island buffers, worker pools, and joint arrays pre-size.
	for step := 0; step < 8; step++ {
		coord.Reset()
		for _, s := range solvers {
			s.WakeUp()
			coord.Stage(s)
		}
		coord.Step()
	}

	allocs := testing.AllocsPerRun(100, func() {
		coord.Reset()
		for _, s := range solvers {
			s.WakeUp()
			coord.Stage(s)
		}
		coord.Step()
	})
	if allocs != 0 {
		t.Fatalf("island-parallel Step allocated %g allocs/op, want 0", allocs)
	}
}

// BenchmarkIslandParallelPileStep measures the island-parallel PGS step over the jointed scene and
// reports allocations, so any regression in the zero-alloc sweep path is surfaced as allocs/op > 0.
func BenchmarkIslandParallelPileStep(b *testing.B) {
	rigid_body.SetFps(120)
	defer rigid_body.SetFps(120)

	coord, solvers, _, _ := buildJointedPileBenchScene(true, 256)

	coord.Reset()
	for _, s := range solvers {
		s.WakeUp()
		coord.Stage(s)
	}
	coord.Step()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		coord.Reset()
		for _, s := range solvers {
			s.WakeUp()
			coord.Stage(s)
		}
		coord.Step()
	}
}
