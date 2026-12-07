package collisions

import (
	"testing"
)

// TestPenetrableDeepPileBlockedByWall verifies the §5.2 fix: when a push chain is
// longer than maxPushDepth and terminates against a static (inelastic) wall, the
// depth-budget truncation must be conservative and report "not penetrable" instead
// of optimistically yielding. Previously doPenetrable/dfsPenetrable returned true at
// max depth with dynamic entries still present, producing false positives that let
// bodies chain-penetrate into a wall-blocked pile.
func TestPenetrableDeepPileBlockedByWall(t *testing.T) {
	const n = maxPushDepth + 2 // 10 bodies: chain longer than the depth budget

	objs := make([]*testObject, n)
	cages := make([]*Cage, n)
	for i := 0; i < n; i++ {
		objs[i] = newTestUprightObject(float64(i*30), 0, 20, 20, 20, 40)
		cages[i] = newTestCage(uint64(i+1), objs[i])
	}

	// Chain: body i pushes into body i+1 along BucketWallEast.
	for i := 0; i < n-1; i++ {
		cages[i].buckets[BucketWallEast].Add(BucketWallEast, cages[i], cages[i+1], nil,
			-0.1, 0.1, -1, 0, 0, float64(i*30+15), 0, 20, 40, ImpactElastic)
	}
	// Last body presses against a static inelastic wall: the chain terminates blocked.
	lastCage := cages[n-1]
	lastBucket := lastCage.buckets[BucketWallEast]
	lastBucket.Add(BucketWallEast, lastCage, nil, nil,
		-0.1, 0.1, -1, 0, 0, float64((n-1)*30+15), 0, 20, 40, ImpactInelastic)

	// The pusher's bucket must report blocked: the wall is beyond the depth budget.
	// from=noEntityId disables seen1 cycle detection (fine for a linear chain);
	// the wall inelastic entry is what must force the conservative false.
	pusherBucket := cages[0].buckets[BucketWallEast]
	if pusherBucket.Penetrable(noEntityId, 0) {
		t.Fatalf("expected wall-blocked deep pile (n=%d > maxPushDepth=%d) to be not penetrable", n, maxPushDepth)
	}
}

// TestPenetrableDeepFreeChainConservativeBlock documents the documented trade-off of
// the §5.2 fix: a free chain longer than maxPushDepth hops cannot be verified within
// the depth budget (the terminal body's bucket lies beyond it), so the conservative
// truncation reports "not penetrable" and the solver resolves the pile positionally
// instead of letting it yield. This is the safe direction: no tunneling, just stiffer
// behavior for chains deeper than the budget (rare in gameplay).
func TestPenetrableDeepFreeChainConservativeBlock(t *testing.T) {
	const n = maxPushDepth + 2 // 10 bodies: chain longer than the depth budget

	objs := make([]*testObject, n)
	cages := make([]*Cage, n)
	for i := 0; i < n; i++ {
		objs[i] = newTestUprightObject(float64(i*30), 0, 20, 20, 20, 40)
		cages[i] = newTestCage(uint64(i+1), objs[i])
	}

	for i := 0; i < n-1; i++ {
		cages[i].buckets[BucketWallEast].Add(BucketWallEast, cages[i], cages[i+1], nil,
			-0.1, 0.1, -1, 0, 0, float64(i*30+15), 0, 20, 40, ImpactElastic)
	}

	// No wall: every bucket in the chain has only dynamic entries, all elastic.
	// But the terminal body's bucket is beyond maxPushDepth, so the conservative
	// truncation fires and the chain reports blocked (positional resolution, safe).
	// from=noEntityId: linear chain, no cycle detection needed.
	pusherBucket := cages[0].buckets[BucketWallEast]
	if pusherBucket.Penetrable(noEntityId, 0) {
		t.Fatalf("expected deep free chain (n=%d > maxPushDepth=%d) to be conservatively blocked", n, maxPushDepth)
	}
}

// TestPenetrableShortChainStillYields guards against regressions in the normal
// (within-budget) case: a short elastic chain with no blockers must stay penetrable.
func TestPenetrableShortChainStillYields(t *testing.T) {
	const n = 3

	objs := make([]*testObject, n)
	cages := make([]*Cage, n)
	for i := 0; i < n; i++ {
		objs[i] = newTestUprightObject(float64(i*30), 0, 20, 20, 20, 40)
		cages[i] = newTestCage(uint64(i+1), objs[i])
	}

	for i := 0; i < n-1; i++ {
		cages[i].buckets[BucketWallEast].Add(BucketWallEast, cages[i], cages[i+1], nil,
			-0.1, 0.1, -1, 0, 0, float64(i*30+15), 0, 20, 40, ImpactElastic)
	}

	pusherBucket := cages[0].buckets[BucketWallEast]
	if !pusherBucket.Penetrable(noEntityId, 0) {
		t.Fatalf("expected short free chain (n=%d) to be penetrable", n)
	}
}
