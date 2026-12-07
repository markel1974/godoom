package engine

import (
	"math"
	"sync/atomic"
	"time"

	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
	"github.com/markel1974/godoom/mr_tech/textures"
)

// DefaultFixedDt is the default fixed physics time step (1/60 s) used by the
// engine's internal accumulator when no explicit value has been configured.
// It is decoupled from the render frame rate: the simulation always advances by
// this amount per substep, regardless of how many frames are rendered.
const DefaultFixedDt = 1.0 / 60.0

// MaxSubSteps caps how many fixed physics substeps a single frame may run. This
// prevents the "spiral of death" when the renderer falls far behind real time:
// any excess accumulated time beyond MaxSubSteps*FixedDt is discarded.
const MaxSubSteps = 8

// fixedDt holds the configured fixed physics time step in seconds. It is read
// without a lock on the hot path via atomic.Value, so it may be updated at
// runtime (e.g. from setup or tests) but must not be written concurrently
// with reads in a way that races with other writers.
var fixedDt atomic.Value // float64

// Instrumentation counters (temporary, for timing diagnosis). They are plain
// atomic counters incremented on the simulation thread; zero-allocation.
var (
	dbgSubSteps  atomic.Int64 // total fixed substeps executed
	dbgSimNanos  atomic.Int64 // total simulated nanoseconds (substeps * fdt)
	dbgClamped   atomic.Int64 // frames whose delta was clamped to maxDelta
	dbgDropped   atomic.Int64 // nanoseconds of accumulated time discarded at the cap
	dbgCalls     atomic.Int64 // advance() calls
	dbgStepsHist atomic.Int64 // histogram-ish: substeps per call, packed as sum
)

// DebugTimestepCounters returns cumulative instrumentation counters:
// substeps executed, simulated nanoseconds, advance() calls, clamped frames,
// and dropped (discarded) accumulated nanoseconds.
func DebugTimestepCounters() (subSteps, simNanos, calls, clamped, dropped int64) {
	return dbgSubSteps.Load(), dbgSimNanos.Load(), dbgCalls.Load(), dbgClamped.Load(), dbgDropped.Load()
}

func init() {
	fixedDt.Store(DefaultFixedDt)
}

// SetFixedDt configures the fixed physics time step (in seconds) used by the
// engine accumulator and exposed to render interpolation. Values <= 0 are
// ignored, keeping the previous value. It is intended to be called once during
// setup, before the first Compute.
func SetFixedDt(dt float64) {
	if dt <= 0.0 {
		return
	}
	fixedDt.Store(dt)
}

// GetFixedDt returns the current fixed physics time step in seconds.
func GetFixedDt() float64 {
	return fixedDt.Load().(float64)
}

// AlignSimulationTimebases configures the downstream physics and animation time
// bases to match the engine's fixed timestep. The rigid_body entity dt (used by
// Cinematic to advance entities per substep) and the textures tick ratio (used
// by the animation ticker) are derived from GetFixedDt() rather than the render
// frame rate, so the simulation advances at a deterministic rate regardless of
// how many frames are rendered.
//
// This is the engine's responsibility because rigid_body and textures are
// independent packages that do not know about each other; the engine sits above
// both and owns the single source of truth for simulation time. Call once
// during setup, after any SetFixedDt configuration and before the first
// Compute. If the fixed dt changes at runtime, call this again to re-align.
func AlignSimulationTimebases() {
	fdt := GetFixedDt()
	physFps := uint64(math.Round(1.0 / fdt))
	if physFps == 0 {
		physFps = 60 // defensive fallback for a misconfigured dt
	}
	rigid_body.SetFps(physFps)
	textures.SetFps(physFps)
}

// advance advances the engine's fixed-timestep accumulator by the real elapsed
// wall time delta and runs the appropriate number of fixed physics substeps.
//
// The accumulator pattern keeps physics deterministic and decoupled from the
// render frame rate: each substep always advances by GetFixedDt(), and the
// leftover time is carried over to the next frame. At most MaxSubSteps substeps
// run per frame; any remaining excess is dropped to avoid the spiral of death.
//
// After stepping, the interpolation alpha (in [0,1]) is stored so the renderer
// can blend between the previous and current transform states for smooth
// motion even when the render rate does not divide evenly into the fixed step.
//
// The physics step is invoked exactly once per accumulated fixed step, in
// order, with the same fixedDt every time, preserving Gauss-Seidel determinism
// within islands.
func (e *Engine) advance(delta time.Duration) {
	fdt := GetFixedDt()
	fdtNanos := time.Duration(fdt * float64(time.Second))
	if fdtNanos <= 0 {
		// Defensive: a misconfigured fixed dt would otherwise stall the sim.
		fdtNanos = time.Second / 60
	}

	// Clamp the incoming delta so a long GC pause or a breakpoint does not
	// enqueue an unbounded burst of substeps.
	maxDelta := time.Duration(MaxSubSteps) * fdtNanos
	if delta < 0 {
		delta = 0
	}
	if delta > maxDelta {
		delta = maxDelta
		dbgClamped.Add(1)
	}

	e.accumulator += delta

	// Run fixed substeps while enough time has accumulated.
	steps := min(int(e.accumulator/fdtNanos), MaxSubSteps)
	for range steps {
		// Snapshot the previous transform state before stepping so the
		// renderer can interpolate between prev and curr at render time.
		e.snapshotPrevious()
		e.stepOnce(fdt)
	}

	// Drop the consumed time; if we hit the substep cap, discard the overflow
	// to keep the accumulator bounded (spiral-of-death guard).
	e.accumulator -= time.Duration(steps) * fdtNanos
	if e.accumulator > maxDelta {
		dbgDropped.Add(int64(e.accumulator - maxDelta))
		e.accumulator = maxDelta
	}

	// Instrumentation (temporary).
	dbgCalls.Add(1)
	dbgSubSteps.Add(int64(steps))
	dbgSimNanos.Add(int64(steps) * int64(fdtNanos))
	dbgStepsHist.Add(int64(steps))

	// Interpolation alpha: fraction of a fixed step elapsed since the last
	// committed substep, in [0,1].
	e.alpha = float64(e.accumulator) / float64(fdtNanos)
	if e.alpha < 0.0 {
		e.alpha = 0.0
	} else if e.alpha > 1.0 {
		e.alpha = 1.0
	}
}

// snapshotPrevious records the current player/entity transform as the previous
// state for render interpolation. It is a no-op placeholder hook: concrete
// interpolation of arbitrary thing transforms is performed by the renderer via
// GetRenderAlpha() and the per-entity prev/curr caches. Keeping it centralized
// here lets future transform caching plug in without touching the step loop.
func (e *Engine) snapshotPrevious() {
	// Intentionally lightweight: the heavy per-entity prev/curr transform
	// caches live in the renderer builder. This hook exists so the engine owns
	// the timing lifecycle and the renderer can query alpha deterministically.
}

// stepOnce runs a single fixed physics substep. It advances the streaming
// volumes, the dynamic solver, and the texture tick using the current engine
// state. The dt argument is the nominal fixed step for this substep; the
// dynamic solver itself reads each entity's per-body dt (seeded from the
// rigid_body SetFps global via NewEntity, or explicitly via Cinematic.SetDt),
// so passing the fixed dt here documents intent and lets future substep
// pipelines thread an explicit dt without changing the call site.
func (e *Engine) stepOnce(dt float64) {
	// AI & External Forces: Wake up things BEFORE physics calculation
	pX, pY, pZ := e.player.GetEntity().GetCenter()
	// Dynamic Streaming
	e.volumes.UpdateStreaming(pX, pY, pZ)
	// Dynamic Solver
	e.things.Compute(pX, pY, pZ)

	e.vi.Update(e.player)
	// Update Textures
	textures.Tick()
}

// GetRenderAlpha returns the interpolation alpha in [0,1] for the current frame.
// Renderers use this to blend between the previous and current transform states
// for smooth motion when the render rate does not divide evenly into the fixed
// physics step. A value of 0 means "use the previous state", 1 means "use the
// current state".
func (e *Engine) GetRenderAlpha() float64 {
	return e.alpha
}
