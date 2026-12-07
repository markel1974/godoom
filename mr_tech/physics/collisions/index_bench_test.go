package collisions

import (
	"testing"
)

// TestBucketCrowdedIndexZeroAlloc verifies that the entity-index fast paths
// (activation via syncEntityIndex, dynamic dedup via indexDynamicMatch, and
// index repair in RemoveEntry) produce zero heap allocations once a bucket
// crosses minEntityIndexThreshold with dynamic entries.
func TestBucketCrowdedIndexZeroAlloc(t *testing.T) {
	objHost := newTestUprightObject(0, 0, 20, 20, 20, 40)
	cageHost := newTestCage(100, objHost)

	const numEntries = 40 // > minEntityIndexThreshold so the index activates
	remotes := make([]*Cage, numEntries)
	for i := 0; i < numEntries; i++ {
		objR := newTestUprightObject(float64(30+i*25), 0, 20, 20, 20, 40)
		remotes[i] = newTestCage(300+uint64(i), objR)
	}

	// Warm up: two full cycles so pools grow and the index activates.
	for cycle := 0; cycle < 2; cycle++ {
		cageHost.Rebuild(0, uint64(cycle+1))
		for i := 0; i < numEntries; i++ {
			cageHost.addToBucketEntry(BucketFloor, remotes[i], nil, 0.0, 0.1, 0, 0, 1, float64(i*10), 0, 0, 20, ImpactElastic)
		}
	}

	b := cageHost.buckets[BucketFloor]
	if !b.indexActive {
		t.Fatalf("expected entity index to be active with %d entries", b.Count())
	}

	// Measure: rebuild the bucket and re-add every dynamic entry (index
	// activation + sync + per-entry index maintenance), then look up and remove
	// one entry per iteration (index repair via removeEntityIndex).
	session := uint64(50)
	allocs := testing.AllocsPerRun(50, func() {
		cageHost.Rebuild(0, session)
		for i := 0; i < numEntries; i++ {
			cageHost.addToBucketEntry(BucketFloor, remotes[i], nil, 0.0, 0.01, 0, 0, 1, float64(i*10), 0, 0, 20, ImpactElastic)
		}
		if !b.HasEntryFor(remotes[5].GetEntity().GetId()) {
			t.Fatalf("expected HasEntryFor to report true for an added entity")
		}
		if !b.RemoveEntry(b.currPool[numEntries-1]) {
			t.Fatalf("expected RemoveEntry to remove last entry")
		}
		session++
	})

	if allocs != 0 {
		t.Fatalf("expected 0 heap allocs in crowded-bucket index path, got %v", allocs)
	}
}

// TestBucketCrowdedIndexSemantics verifies correctness of the index fast paths
// on a crowded bucket: dedup returns the existing entry, HasEntryFor agrees
// with the pool contents, and index repair keeps lookups consistent after
// swap-remove.
func TestBucketCrowdedIndexSemantics(t *testing.T) {
	objHost := newTestUprightObject(0, 0, 20, 20, 20, 40)
	cageHost := newTestCage(100, objHost)

	const numEntries = 40
	remotes := make([]*Cage, numEntries)
	for i := 0; i < numEntries; i++ {
		objR := newTestUprightObject(float64(30+i*25), 0, 20, 20, 20, 40)
		remotes[i] = newTestCage(300+uint64(i), objR)
	}

	cageHost.Rebuild(0, 1)
	b := cageHost.buckets[BucketFloor]
	for i := 0; i < numEntries; i++ {
		cageHost.addToBucketEntry(BucketFloor, remotes[i], nil, 0.0, 0.1, 0, 0, 1, float64(i*10), 0, 0, 20, ImpactElastic)
	}
	if !b.indexActive {
		t.Fatalf("expected index active after warm-up")
	}

	// HasEntryFor matches pool contents for every entity.
	for i := 0; i < numEntries; i++ {
		id := remotes[i].GetEntity().GetId()
		if !b.HasEntryFor(id) {
			t.Fatalf("HasEntryFor(%d) = false, expected true", id)
		}
	}
	if b.HasEntryFor(9999) {
		t.Fatalf("HasEntryFor(9999) = true, expected false")
	}

	// Dynamic dedup: re-adding an existing entity at the same point must not
	// create a new entry.
	before := b.Count()
	cageHost.addToBucketEntry(BucketFloor, remotes[5], nil, 0.0, 0.01, 0, 0, 1, 50, 0, 0, 20, ImpactElastic)
	if b.Count() != before {
		t.Fatalf("dedup failed: count went from %d to %d", before, b.Count())
	}

	// Remove a middle entry and verify the index repair keeps HasEntryFor
	// consistent for all remaining entities. Entries were added in order, so
	// pool index i holds remotes[i]; removing index 10 removes remotes[10].
	target := b.currPool[10]
	if !b.RemoveEntry(target) {
		t.Fatalf("RemoveEntry returned false for middle entry")
	}
	if b.HasEntryFor(target.rCage.GetEntity().GetId()) {
		t.Fatalf("HasEntryFor still true after removal")
	}
	removedId := remotes[10].GetEntity().GetId()
	for i := 0; i < numEntries; i++ {
		id := remotes[i].GetEntity().GetId()
		want := id != removedId
		if got := b.HasEntryFor(id); got != want {
			t.Fatalf("HasEntryFor(%d) = %v after middle removal, want %v", id, got, want)
		}
	}
}
