package collisions

import (
	"testing"
)

// TestBucketWarmStartZeroAlloc verifies that the warm-start optimization path
// (matchWarmStart + warmCandidates) produces zero heap allocations when the
// cache is populated and the bucket is crowded (130 entries, multiple targets).
func TestBucketWarmStartZeroAlloc(t *testing.T) {
	// Setup: host cage + 130 remote cages spread across 10 distinct target IDs.
	objHost := newTestUprightObject(0, 0, 20, 20, 20, 40)
	cageHost := newTestCage(100, objHost)

	const numEntries = 130
	const numTargets = 10
	remotes := make([]*Cage, numEntries)
	for i := 0; i < numEntries; i++ {
		targetId := uint64(i % numTargets) // cycle through 10 targets
		objR := newTestUprightObject(float64(30+i*25), 0, 20, 20, 20, 40)
		remotes[i] = newTestCage(200+targetId, objR) // same ID for same target
		_ = targetId                                 // silence unused warning
	}

	// Warm up: two Rebuild cycles to expand pools and populate prevPool.
	for cycle := 0; cycle < 2; cycle++ {
		cageHost.Rebuild(0, uint64(cycle+1))
		for i := 0; i < numEntries; i++ {
			cageHost.addToBucketEntry(BucketFloor, remotes[i], nil, 0.0, 0.1, 0, 0, 1, float64(i*10), 0, 0, 20, ImpactElastic)
		}
	}

	b := cageHost.buckets[BucketFloor]
	if b.Count() != numEntries {
		t.Fatalf("expected %d entries, got %d", numEntries, b.Count())
	}

	// Force warmCandidates cache population by calling matchWarmStart on a known target.
	// This ensures the cache is valid before measuring allocs.
	b.Rebuild()
	eSeed := b.Add(BucketFloor, cageHost, remotes[0], nil, 0.0, 0.01, 0, 0, 1, 0, 0, 0, 0, ImpactElastic)
	if eSeed == nil {
		t.Fatalf("seed entry failed")
	}
	b.matchWarmStart(eSeed)

	// Measure: re-add all entries with warm-start matching active.
	session := uint64(50)
	allocs := testing.AllocsPerRun(50, func() {
		cageHost.Rebuild(0, session)
		for i := 0; i < numEntries; i++ {
			cageHost.addToBucketEntry(BucketFloor, remotes[i], nil, 0.0, 0.01, 0, 0, 1, float64(i*10), 0, 0, 20, ImpactElastic)
		}
		session++
	})

	if allocs != 0 {
		t.Fatalf("expected 0 heap allocs in warm-start path with populated cache, got %v", allocs)
	}
}
