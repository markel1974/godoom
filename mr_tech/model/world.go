package model

import (
	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/ithing"
	"github.com/markel1974/godoom/mr_tech/model/materials"
	"github.com/markel1974/godoom/mr_tech/model/things"
)

// World represents the runtime game world, coordinating entities, lighting, materials, and environment data.
type World struct {
	gScale      geometry.XYZ
	lightmaps   []*config.Lightmap
	envMaps     map[string][6][]byte
	volumes     *Volumes
	player      *things.Player
	lights      *Lights
	things      *Things
	calibration *Calibration
	ui          []ithing.IThing
	mat         *materials.Materials
}

// NewWorld creates an empty World with its handlers and resources unset.
func NewWorld() *World {
	return &World{}
}

// GetMaterials returns the world's material manager.
func (r *World) GetMaterials() *materials.Materials {
	return r.mat
}

// GetThings returns the world's thing handler.
func (r *World) GetThings() *Things {
	return r.things
}

// GetUI returns the world's UI things.
func (r *World) GetUI() []ithing.IThing {
	return r.ui
}

// GetVolumes returns the world's volume handler.
func (r *World) GetVolumes() *Volumes {
	return r.volumes
}

// GetPlayer returns the player associated with the world.
func (r *World) GetPlayer() *things.Player {
	return r.player
}

// GetLights returns the world's lights collection.
func (r *World) GetLights() *Lights {
	return r.lights
}

// GetCalibration returns the calibration data associated with the world.
func (r *World) GetCalibration() *Calibration {
	return r.calibration
}

// GetLightmaps returns the world's baked lightmaps.
func (r *World) GetLightmaps() []*config.Lightmap {
	return r.lightmaps
}

// GetEnvMaps returns the world's environment maps keyed by name, each containing six face byte slices.
func (r *World) GetEnvMaps() map[string][6][]byte {
	return r.envMaps
}

// SetScale assigns the world's global scale factor.
func (r *World) SetScale(scale geometry.XYZ) {
	r.gScale = scale
}

// SetMaterials assigns the materials collection used by the world.
func (r *World) SetMaterials(mat *materials.Materials) {
	r.mat = mat
}

// SetThings assigns the handler responsible for managing things in the world.
func (r *World) SetThings(th *Things) {
	r.things = th
}

// SetUI sets the UI things for the world.
func (r *World) SetUI(ui []ithing.IThing) {
	r.ui = ui
}

// SetVolumes sets the volume handler used for spatial queries and deformation.
func (r *World) SetVolumes(vh *Volumes) {
	r.volumes = vh
}

// SetPlayer assigns the player instance associated with the world.
func (r *World) SetPlayer(p *things.Player) {
	r.player = p
}

// SetLights assigns the light handler used by the world.
func (r *World) SetLights(l *Lights) {
	r.lights = l
}

// SetCalibration sets the calibration data used by the world.
func (r *World) SetCalibration(cal *Calibration) {
	r.calibration = cal
}

// SetLightmaps sets the baked lightmap images for the world.
func (r *World) SetLightmaps(lm []*config.Lightmap) {
	r.lightmaps = lm
}

// SetEnvMaps sets the world's environment map data keyed by identifier.
func (r *World) SetEnvMaps(em map[string][6][]byte) {
	r.envMaps = em
}
