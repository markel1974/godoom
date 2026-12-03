package collisions

import (
	"testing"

	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

func newKinematicPlatformSolver(cx, cy, cz, w, h, d float64, canSleep bool, onElastic CollisionT) (*Solver, *Cage, *solverParentFace) {
	solver := NewSolver(true, 1000.0, 0.0, 0.2, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 0.0)
	ent := solver.GetEntity()
	ent.SetKinematic(true)
	ent.Rebuild(cx-w*0.5, cy-h*0.5, cz-d*0.5, w, h, d)
	ent.SetKeepUpright(false)
	ent.SetOnGround(false)
	obj := &testObject{solver: solver, ent: ent, box: aabb.NewAABB()}
	_ = solver.Setup(obj)
	solver.SetIgnoreStatic(true)
	solver.SetCanSleep(canSleep)
	solver.SetElasticCollision(onElastic)
	solver.SetInelasticCollision(noopCollision)
	topZ := d * 0.5
	topFace := &solverParentFace{
		testFace: newTestFace([3]float64{-w * 0.5, -h * 0.5, topZ}, [3]float64{w * 0.5, -h * 0.5, topZ}, [3]float64{0, h * 0.5, topZ}, 0, 0, 1),
		parent:   solver,
	}
	return solver, solver.GetCage(), topFace
}

func TestKinematicStepUpSymmetryBothOrders(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	for _, parallel := range []bool{false, true} {
		for _, actorFirst := range []bool{true, false} {
			floorObj := newTestUprightObject(0, 0, -5, 1000, 1000, 10)
			floor := &solverParentFace{
				testFace: newTestFace([3]float64{-500, -500, 0}, [3]float64{500, -500, 0}, [3]float64{0, 500, 0}, 0, 0, 1),
				parent:   floorObj.solver,
			}

			var touchCount int
			var sActor, sPlat *Solver
			var cActor, cPlat *Cage
			var fPlat *solverParentFace
			if actorFirst {
				sActor, cActor = newDynamicCoordinatorSolver(-90, 0, 23, 40, 40, 46, false)
				sActor.SetMaxStep(23)
				sPlat, cPlat, fPlat = newKinematicPlatformSolver(0, 0, -16, 128, 128, 64, false, func(other aabb.IObject, _ float64) {
					if other == sActor.GetObject() {
						touchCount++
					}
				})
				cActor.id = 1
				cPlat.id = 2
			} else {
				sPlat, cPlat, fPlat = newKinematicPlatformSolver(0, 0, -16, 128, 128, 64, false, func(other aabb.IObject, _ float64) {
					if other == sActor.GetObject() {
						touchCount++
					}
				})
				sActor, cActor = newDynamicCoordinatorSolver(-90, 0, 23, 40, 40, 46, false)
				sActor.SetMaxStep(23)
				cPlat.id = 1
				cActor.id = 2
			}
			fActor := &solverParentFace{
				testFace: newTestFace([3]float64{-20, -20, -23}, [3]float64{20, -20, -23}, [3]float64{0, 20, -23}, 0, 0, 1),
				parent:   sActor,
			}

			clampFloor := func(cage *Cage) {
				solver := cage.GetSolver()
				ox, oy, oz, odx, ody, odz, otx, oty, otz, lAABB := cage.StaticFacesBeginClamp()
				solver.StaticFaceClamp(lAABB, floor)
				solver.StaticFaceFlushClamp(lAABB)
				cage.StaticFacesEndClamp(ox, oy, oz, odx, ody, odz, otx, oty, otz)
			}

			queryFn := func(cage *Cage, wake WakeRunningFn) {
				if cage == cActor {
					cage.AddFace(floor, nil)
					cage.Commit(nil)
					if cage.DynamicFacesCanAcquire(cPlat) {
						cage.AddFace(fPlat, fActor)
						cage.Commit(cPlat)
					}
				} else if cage == cPlat {
					if cage.DynamicFacesCanAcquire(cActor) {
						cage.AddFace(fActor, fPlat)
						cage.Commit(cActor)
					}
				}
			}

			coord := NewCoordinator(10, 16, queryFn, clampFloor)
			coord.SetParallelAcquire(parallel)
			coord.parallelMinBodies = 2

			for range 30 {
				sActor.GetEntity().SetVx(120)
				coord.Reset()
				coord.Stage(sActor)
				coord.Stage(sPlat)
				coord.Step()
			}

			ax, _, az := sActor.GetEntity().GetCenter()
			if ax <= -64.0 {
				t.Fatalf("parallel=%v actorFirst=%v blocked before lip=16 platform: ax=%.2f baseZ=%.2f", parallel, actorFirst, ax, az-23)
			}
			if az-23 < 15.8 {
				t.Fatalf("parallel=%v actorFirst=%v failed to step onto lip=16 platform: baseZ=%.2f", parallel, actorFirst, az-23)
			}
			if touchCount == 0 {
				t.Fatalf("parallel=%v actorFirst=%v expected NotifyTouch on kinematic platform during step-up", parallel, actorFirst)
			}
		}
	}
}

func TestKinematicFlushFloorTouchNotificationAndWakeBothOrders(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	for _, actorFirst := range []bool{true, false} {
		for _, startSleeping := range []bool{false, true} {
			var touched int
			var sActor, sPlat *Solver
			var cActor, cPlat *Cage
			var fPlat *solverParentFace

			if actorFirst {
				sActor, cActor = newDynamicCoordinatorSolver(0, 0, 23, 40, 40, 46, false)
				sActor.SetMaxStep(23)
				sActor.GetEntity().SetOnGround(true)
				sPlat, cPlat, fPlat = newKinematicPlatformSolver(0, 0, -32, 128, 128, 64, true, func(other aabb.IObject, _ float64) {
					if other == sActor.GetObject() {
						touched++
					}
				})
				cActor.id = 1
				cPlat.id = 2
			} else {
				sPlat, cPlat, fPlat = newKinematicPlatformSolver(0, 0, -32, 128, 128, 64, true, func(other aabb.IObject, _ float64) {
					if other == sActor.GetObject() {
						touched++
					}
				})
				sActor, cActor = newDynamicCoordinatorSolver(0, 0, 23, 40, 40, 46, false)
				sActor.SetMaxStep(23)
				sActor.GetEntity().SetOnGround(true)
				cPlat.id = 1
				cActor.id = 2
			}
			fActor := &solverParentFace{
				testFace: newTestFace([3]float64{-20, -20, -23}, [3]float64{20, -20, -23}, [3]float64{0, 20, -23}, 0, 0, 1),
				parent:   sActor,
			}

			if startSleeping {
				sPlat.EnterSleep()
			}

			queryFn := func(cage *Cage, wake WakeRunningFn) {
				if cage == cActor {
					if !cage.DynamicFacesCanAcquire(cPlat) {
						return
					}
					wasSleeping := sPlat.IsSleeping()
					cage.AddFace(fPlat, fActor)
					if wasSleeping {
						if !cage.DynamicFacesWillHit(cPlat) {
							cage.DynamicFacesDiscardPending()
							return
						}
						if cage.DynamicFacesShouldWake(cPlat) {
							wake(sPlat)
						}
					}
					cage.Commit(cPlat)
				} else if cage == cPlat {
					if !cage.DynamicFacesCanAcquire(cActor) {
						return
					}
					cage.AddFace(fActor, fPlat)
					cage.Commit(cActor)
				}
			}

			coord := NewCoordinator(10, 16, queryFn, func(*Cage) {})
			coord.Reset()
			coord.Stage(sActor)
			if !sPlat.IsSleeping() {
				coord.Stage(sPlat)
			}
			coord.Step()

			if !sActor.GetEntity().IsOnGround() {
				t.Fatalf("actorFirst=%v startSleeping=%v expected flush floor support to keep actor grounded", actorFirst, startSleeping)
			}
			if sPlat.IsSleeping() {
				t.Fatalf("actorFirst=%v startSleeping=%v expected flush actor support to wake sleeping kinematic floor", actorFirst, startSleeping)
			}
			if touched == 0 {
				t.Fatalf("actorFirst=%v startSleeping=%v expected flush contact to deliver touch notification", actorFirst, startSleeping)
			}
		}
	}
}
