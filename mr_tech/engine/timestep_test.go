package engine

import (
	"testing"
	"time"

	"github.com/markel1974/godoom/mr_tech/textures"
)

// The engine package has no parallel tests, and textures.GlobalTick() is a
// process-global counter incremented exactly once per fixed physics substep
// (stepOnce -> textures.Tick). Measuring its delta around engine calls is
// therefore a reliable, allocation-free step counter for these tests.

// fixedDtNanos mirrors the engine's own conversion of the fixed dt to nanoseconds.
func fixedDtNanos() time.Duration {
	fdt := GetFixedDt()
	return time.Duration(fdt * float64(time.Second))
}

// TestComputeIsExactlyOneFixedStep pins the one-step-per-call contract of the
// no-arg Compute(): every call runs exactly one fixed substep and never touches
// the wall-clock accumulator.
func TestComputeIsExactlyOneFixedStep(t *testing.T) {
	en := newTestEngineWorld(t)

	before := textures.GlobalTick()
	en.Compute()
	after := textures.GlobalTick()
	if after-before != 1 {
		t.Fatalf("Compute() must run exactly one fixed substep, got %d", after-before)
	}

	if en.accumulator != 0 {
		t.Fatalf("Compute() must not advance the accumulator, got %v", en.accumulator)
	}
	if en.alpha != 0 {
		t.Fatalf("Compute() must not touch the render alpha, got %v", en.alpha)
	}
}

// TestAdvanceRunsFixedSubstepsAndCarriesLeftover pins the accumulator pattern:
// substeps only run once a full fixed dt has accumulated, and the leftover is
// carried over to the next frame.
func TestAdvanceRunsFixedSubstepsAndCarriesLeftover(t *testing.T) {
	prev := GetFixedDt()
	defer SetFixedDt(prev)
	SetFixedDt(DefaultFixedDt)

	en := newTestEngineWorld(t)
	fdt := fixedDtNanos() // ~16.667ms

	// 8ms: not enough for a step; leftover carried.
	start := textures.GlobalTick()
	en.ComputeWithDelta(8 * time.Millisecond)
	if got := textures.GlobalTick() - start; got != 0 {
		t.Fatalf("first 8ms delta must run 0 substeps, got %d", got)
	}
	if en.accumulator != 8*time.Millisecond {
		t.Fatalf("accumulator must carry 8ms, got %v", en.accumulator)
	}
	wantAlpha := float64(8*time.Millisecond) / float64(fdt)
	if d := en.alpha - wantAlpha; d > 1e-9 || d < -1e-9 {
		t.Fatalf("alpha after 8ms carry: want ~%.6f, got %.6f", wantAlpha, en.alpha)
	}

	// Another 8ms: 16ms total, still below one fixed step.
	start = textures.GlobalTick()
	en.ComputeWithDelta(8 * time.Millisecond)
	if got := textures.GlobalTick() - start; got != 0 {
		t.Fatalf("second 8ms delta must run 0 substeps, got %d", got)
	}
	if en.accumulator != 16*time.Millisecond {
		t.Fatalf("accumulator must carry 16ms, got %v", en.accumulator)
	}

	// 1ms more: 17ms total crosses one fixed step -> exactly 1 substep,
	// leftover ~0.33ms carried.
	start = textures.GlobalTick()
	en.ComputeWithDelta(1 * time.Millisecond)
	if got := textures.GlobalTick() - start; got != 1 {
		t.Fatalf("crossing one fixed step must run exactly 1 substep, got %d", got)
	}
	wantAcc := 17*time.Millisecond - fdt
	if d := time.Duration(en.accumulator) - wantAcc; d > time.Millisecond || d < -time.Millisecond {
		t.Fatalf("leftover after 1 substep: want ~%v, got %v", wantAcc, en.accumulator)
	}
	if en.alpha < 0.0 || en.alpha > 1.0 {
		t.Fatalf("alpha must stay in [0,1], got %v", en.alpha)
	}
}

// TestAdvanceClampsToMaxSubSteps pins the spiral-of-death guard: a huge delta
// runs at most MaxSubSteps substeps and the overflow is discarded.
func TestAdvanceClampsToMaxSubSteps(t *testing.T) {
	prev := GetFixedDt()
	defer SetFixedDt(prev)
	SetFixedDt(DefaultFixedDt)

	en := newTestEngineWorld(t)

	start := textures.GlobalTick()
	en.ComputeWithDelta(10 * time.Second) // far beyond the cap
	if got := textures.GlobalTick() - start; got != MaxSubSteps {
		t.Fatalf("huge delta must run exactly MaxSubSteps=%d substeps, got %d", MaxSubSteps, got)
	}
	// Overflow discarded: accumulator must be bounded by one max window.
	if en.accumulator > time.Duration(MaxSubSteps)*fixedDtNanos() {
		t.Fatalf("accumulator must stay bounded after clamp, got %v", en.accumulator)
	}
	if en.alpha < 0.0 || en.alpha > 1.0 {
		t.Fatalf("alpha must stay in [0,1], got %v", en.alpha)
	}

	// The engine must still be functional after the clamp.
	start = textures.GlobalTick()
	en.ComputeWithDelta(fixedDtNanos())
	if got := textures.GlobalTick() - start; got != 1 {
		t.Fatalf("engine must keep stepping after clamp, got %d substeps", got)
	}
}

// TestAdvanceIgnoresNegativeDelta pins that negative deltas (bad clocks) are
// treated as zero and never run substeps or corrupt the accumulator.
func TestAdvanceIgnoresNegativeDelta(t *testing.T) {
	en := newTestEngineWorld(t)

	start := textures.GlobalTick()
	en.ComputeWithDelta(-time.Second)
	if got := textures.GlobalTick() - start; got != 0 {
		t.Fatalf("negative delta must run 0 substeps, got %d", got)
	}
	if en.accumulator < 0 {
		t.Fatalf("accumulator must never go negative, got %v", en.accumulator)
	}
	if en.alpha != 0 {
		t.Fatalf("alpha must stay 0 for a negative delta, got %v", en.alpha)
	}
}

// TestComputeWithDeltaExactFitDeterminism pins that feeding exact fixed-dt
// deltas produces the same substep cadence as the no-arg Compute() path:
// N calls of ComputeWithDelta(fdt) == N calls of Compute(), and the
// accumulator drains to exactly zero with alpha == 0.
func TestComputeWithDeltaExactFitDeterminism(t *testing.T) {
	prev := GetFixedDt()
	defer SetFixedDt(prev)
	SetFixedDt(DefaultFixedDt)

	fdt := fixedDtNanos()
	const frames = 10

	enA := newTestEngineWorld(t)
	startA := textures.GlobalTick()
	for i := 0; i < frames; i++ {
		enA.Compute()
	}
	stepsA := textures.GlobalTick() - startA

	enB := newTestEngineWorld(t)
	startB := textures.GlobalTick()
	for i := 0; i < frames; i++ {
		enB.ComputeWithDelta(fdt)
	}
	stepsB := textures.GlobalTick() - startB

	if stepsA != frames || stepsB != frames {
		t.Fatalf("both paths must run %d substeps, got Compute=%d ComputeWithDelta=%d", frames, stepsA, stepsB)
	}
	if enB.accumulator != 0 {
		t.Fatalf("exact-fit deltas must drain the accumulator to zero, got %v", enB.accumulator)
	}
	if enB.alpha != 0 {
		t.Fatalf("exact-fit deltas must leave alpha at 0, got %v", enB.alpha)
	}
}

// TestComputeWithDeltaZeroAlloc pins the zero-allocation contract of the
// render-loop hot path: once warmed up, ComputeWithDelta must not allocate,
// whether or not the delta triggers a substep.
func TestComputeWithDeltaZeroAlloc(t *testing.T) {
	prev := GetFixedDt()
	defer SetFixedDt(prev)
	SetFixedDt(DefaultFixedDt)

	fdt := fixedDtNanos()
	en := newTestEngineWorld(t)

	// Warm up: allocator, streaming volumes, texture tick.
	for i := 0; i < 32; i++ {
		en.ComputeWithDelta(fdt)
	}

	// Substep-triggering path (the steady 60Hz render-loop case).
	if allocs := testing.AllocsPerRun(200, func() {
		en.ComputeWithDelta(fdt)
	}); allocs != 0 {
		t.Fatalf("ComputeWithDelta(fixedDt) must be zero-alloc, got %v allocs/op", allocs)
	}

	// Non-triggering path (sub-60Hz frames that only accumulate).
	if allocs := testing.AllocsPerRun(200, func() {
		en.ComputeWithDelta(time.Millisecond)
	}); allocs != 0 {
		t.Fatalf("ComputeWithDelta(sub-fixed-dt) must be zero-alloc, got %v allocs/op", allocs)
	}
}