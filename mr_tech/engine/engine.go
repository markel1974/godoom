package engine

import (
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

// Compute updates the game state by synchronizing the player, processing AI, applying physics, and updating the view matrix.
func (e *Engine) Compute() {
	// AI & External Forces: Wake up things BEFORE physics calculation
	pX, pY, pZ := e.player.GetEntity().GetCenter()
	// Dynamic Streaming
	e.volumes.UpdateStreaming(pX, pY, pZ)
	// Dynamic Solver
	e.things.Compute(pX, pY, pZ)
	// Post-Sync ViewMatrix
	e.vi.Update(e.player)
	// Update Textures
	textures.Tick()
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
