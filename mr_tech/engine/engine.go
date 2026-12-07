package engine

import (
	"time"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model"
	"github.com/markel1974/godoom/mr_tech/model/things"
	"github.com/markel1974/godoom/mr_tech/textures"
)

// Engine represents the core structure for managing game components and interactions.
type Engine struct {
	things      *model.Things
	player      *things.Player
	volumes     *model.Volumes
	lights      *model.Lights
	calibration *model.Calibration
	lightmaps   []*config.Lightmap
	envMaps     map[string][6][]byte
	vi          *ViewMatrix

	// Fixed-timestep accumulator state (see timestep.go). The physics pipeline
	// advances in discrete GetFixedDt() substeps driven by real wall time, so
	// the simulation is decoupled from the render frame rate. alpha is the
	// interpolation fraction for the renderer.
	accumulator time.Duration
	alpha       float64
}

// NewEngine creates and initializes a new Engine instance with the specified width, height, and maximum queue size.
func NewEngine() *Engine {
	return &Engine{
		things:  nil,
		volumes: nil,
		player:  nil,
		lights:  nil,
	}
}

// GetPlayer returns the current player instance managed by the engine.
func (e *Engine) GetPlayer() *things.Player {
	return e.player
}

// GetTextures retrieves the ITextures instance, providing access to texture names and indexed textures.
func (e *Engine) GetTextures() textures.ITextures {
	return e.things.GetTextures()
}

// GetThings returns the Things instance managed by the Engine.
func (e *Engine) GetThings() *model.Things {
	return e.things
}

// GetLights retrieves the list of light sources currently managed by the engine.
func (e *Engine) GetLights() *model.Lights {
	return e.lights
}

// Setup initializes the Engine using the provided configuration, creating volumes, player, things, things, and the portal.
func (e *Engine) Setup(cfg *config.Root) error {
	compiler := model.NewCompiler()
	if err := compiler.Compile(cfg); err != nil {
		return err
	}
	e.player = compiler.GetPlayer()
	e.things = compiler.GetThings()
	e.things.ClearConfig()
	e.lights = compiler.GetLights()
	e.calibration = compiler.GetCalibration()
	e.volumes = compiler.GetVolumes()
	e.lightmaps = compiler.GetLightmaps()
	e.envMaps = compiler.GetEnvMaps()
	e.vi = NewViewMatrix()
	if err := e.vi.Setup(e.volumes); err != nil {
		return err
	}
	e.player.SetAimResolver(e.resolveAimTarget)
	return nil
}

func (e *Engine) resolveAimTarget() (geometry.XYZ, bool) {
	return e.vi.ComputeAimTarget(e.player, e.volumes, e.things, DefaultAimMaxDistance)
}

// Fire triggers the player's weapon aimed at the current ViewMatrix reticle target.
func (e *Engine) Fire(id string) bool {
	return e.player.Fire(id)
}

// Compute updates the game state by advancing the simulation exactly one fixed
// physics substep. It is the no-arg entry point used by tests and any caller
// that drives the engine manually at a fixed cadence: one Compute() == one
// deterministic step, exactly as before the fixed-timestep refactor. The render
// loop instead uses ComputeWithDelta, which owns a wall-clock accumulator.
func (e *Engine) Compute() {
	e.snapshotPrevious()
	e.stepOnce(GetFixedDt())
}

// ComputeWithDelta advances the game state by an explicit real-time delta,
// running the appropriate number of fixed physics substeps via the internal
// accumulator. Use this from a render loop that measures its own frame delta:
// the engine decides how many fixed steps to run (clamped by MaxSubSteps) so
// the simulation is decoupled from the render frame rate. It also updates the
// render interpolation alpha exposed by GetRenderAlpha().
func (e *Engine) ComputeWithDelta(delta time.Duration) {
	e.advance(delta)
}

// GetViewMatrix returns the engine's current view matrix used for rendering.
func (e *Engine) GetViewMatrix() *ViewMatrix {
	return e.vi
}

// GetCalibration retrieves calibration parameters used for rendering, derived from the volumes' spatial configuration.
func (e *Engine) GetCalibration() *model.Calibration {
	return e.calibration
}

// GetVolumes returns the Volumes instance currently managed by the Engine.
func (e *Engine) GetVolumes() *model.Volumes {
	return e.volumes
}

// GetLightmaps returns baked 2D lightmap images associated with the world.
func (e *Engine) GetLightmaps() []*config.Lightmap {
	return e.lightmaps
}

// GetEnvMaps returns configured 6-face environment cubemaps associated with the world.
func (e *Engine) GetEnvMaps() map[string][6][]byte {
	return e.envMaps
}

// GetRenderAlpha returns the interpolation alpha in [0,1] for the current frame.
// Renderers use this to blend between the previous and current transform states
// for smooth motion when the render rate does not divide evenly into the fixed
// physics step. A value of 0 means "use the previous state", 1 means "use the
// current state".
func (e *Engine) GetRenderAlpha() float64 {
	return e.alpha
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
