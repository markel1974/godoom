package engine

import (
	"math"
	"sync/atomic"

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
