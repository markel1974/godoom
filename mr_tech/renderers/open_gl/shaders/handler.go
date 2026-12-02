package shaders

import (
	"github.com/markel1974/godoom/mr_tech/model"
	"github.com/markel1974/godoom/mr_tech/model/things"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/api"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/gpu/queries"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/gpu/vramtex"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/metrics"
)

type IFrameLights interface {
	GetSceneDir() (float32, float32, float32)

	GetSceneColorInt() (float32, float32, float32, float32)

	HasSceneDir() bool
}

// Handler manages rendering components, graphical settings, metrics, and the overall rendering pipeline configuration.
type Handler struct {
	ctx api.IContext
	tex *vramtex.Textures
	cal *model.Calibration

	fbW int32
	fbH int32

	mapMetrics *metrics.Map

	handMetrics *metrics.Map

	flash               *things.Flash
	flashlightMetrics   *metrics.Flashlight
	shadowLightsMetrics *metrics.ShadowLights
	sunCSM              *metrics.SunCSM
	atmosphereFog       *metrics.AtmosphereFog

	main        *Main
	sky         *Sky
	geometry    *Geometry
	ssao        *SSAO
	blur        *Blur
	depth       *Depth
	lights      *Lights
	shadowLight *ShadowLight
	post        *Post
	bloom       *Bloom
	occlusion   *Occlusion
	additive    *Additive
	liquid      *Liquid
	deferred    *Deferred
	profiler    *queries.GpuProfiler

	emissiveIntensity float32
	aoFactor          float32
	exposure          float32
	contrast          float32
	saturation        float32
	bloomIntensity    float32
	bloomBlur         int32
	kernelSize        int32
	noiseTextureSize  int32
	radius            float32
	bias              float32
	hvPassages        int32
	internalPassages  int32

	sunUserOverride bool
}

// NewHandler initializes and returns a new instance of Handler with the specified vertex and light stride values.
func NewHandler(vStride, lStride int32) *Handler {
	return &Handler{
		//TODO Dynamic
		emissiveIntensity: 4.0,
		aoFactor:          0.8,

		exposure:       0.1,
		contrast:       1.05,
		saturation:     1.0,
		bloomIntensity: 0.05,
		bloomBlur:      1,

		kernelSize:       64, //GPU ITERATION
		noiseTextureSize: 4 * 4,
		radius:           24.0,
		bias:             0.08,

		hvPassages:       5,
		internalPassages: 3, //GPU ITERATION

		additive:    NewAdditive(),
		bloom:       NewBloom(), //TODO passaggi orizzontali e verticali dalla configurazione
		blur:        NewBlur(),
		deferred:    NewDeferred(lStride),
		depth:       NewDepth(8), //TODO numero di shadowLights dalla configurazione
		geometry:    NewGeometry(),
		lights:      NewLights(lStride),
		liquid:      NewLiquid(),
		main:        NewMain(vStride),
		occlusion:   NewOcclusion(),
		post:        NewPost(),
		shadowLight: NewShadowLight(),
		sky:         NewSky(),
		ssao:        NewSSAO(),
	}
}

// Setup initializes the Handler by configuring context, calibration, flash, and various metrics and components.
func (h *Handler) Setup(ctx api.IContext, tex *vramtex.Textures, cal *model.Calibration, flash *things.Flash, fbW, fbH int32) error {
	h.ctx = ctx
	h.tex = tex
	h.cal = cal
	h.flash = flash
	h.fbW = fbW
	h.fbH = fbH
	if cal != nil && cal.AoFactor > 0 {
		h.aoFactor = float32(cal.AoFactor)
	}

	h.profiler = queries.NewGpuProfiler(h.ctx, rigid_body.GetFps())
	h.mapMetrics = metrics.NewMap()
	h.mapMetrics.SetOrthoSize(float32(h.cal.OrthoSize), float32(h.cal.ZNear), float32(h.cal.ZFar)+4.0)
	h.mapMetrics.SetCenter(float32(h.cal.MapCenterX), float32(h.cal.MapCenterZ), float32(h.cal.LightCamY)+2.0)

	h.handMetrics = metrics.NewMap()
	h.handMetrics.SetOrthoSize(float32(h.cal.OrthoSize), float32(h.cal.ZNear), float32(h.cal.ZFar)+4.0)

	h.flashlightMetrics = metrics.NewFlashlight(h.flash)

	h.shadowLightsMetrics = metrics.NewShadowLights()
	h.sunCSM = metrics.NewSunCSM()
	h.sunCSM.ConfigureFromCalibration(h.cal)
	h.atmosphereFog = metrics.NewAtmosphereFog()
	h.atmosphereFog.ConfigureFromCalibration(h.cal)

	if err := h.additive.Setup(h); err != nil {
		return err
	}
	if err := h.bloom.Setup(h); err != nil {
		return err
	}
	if err := h.blur.Setup(h); err != nil {
		return err
	}
	if err := h.deferred.Setup(h); err != nil {
		return err
	}
	if err := h.depth.Setup(h); err != nil {
		return err
	}
	if err := h.geometry.Setup(h); err != nil {
		return err
	}
	if err := h.lights.Setup(h); err != nil {
		return err
	}
	if err := h.liquid.Setup(h); err != nil {
		return err
	}
	if err := h.main.Setup(h); err != nil {
		return err
	}
	if err := h.occlusion.Setup(h); err != nil {
		return err
	}
	if err := h.post.Setup(h); err != nil {
		return err
	}
	if err := h.shadowLight.Setup(h); err != nil {
		return err
	}
	if err := h.sky.Setup(h); err != nil {
		return err
	}
	if err := h.ssao.Setup(h); err != nil {
		return err
	}
	return nil
}

// GetContext retrieves the IContext instance associated with the Handler.
func (h *Handler) GetContext() api.IContext {
	return h.ctx
}

// GetTextures returns the texture collection managed by the handler.
func (h *Handler) GetTextures() *vramtex.Textures {
	return h.tex
}

// GetProfiler retrieves the GpuProfiler instance associated with the Handler.
func (h *Handler) GetProfiler() *queries.GpuProfiler {
	return h.profiler
}

// GetCalibration retrieves the calibration settings associated with the Handler, returning a pointer to a Calibration object.
func (h *Handler) GetCalibration() *model.Calibration {
	return h.cal
}

// GetMapMetrics returns the map metrics associated with the Handler.
func (h *Handler) GetMapMetrics() *metrics.Map {
	return h.mapMetrics
}

// GetHandMetrics returns the handler's hand metrics map.
func (h *Handler) GetHandMetrics() *metrics.Map {
	return h.handMetrics
}

// GetFlashlightMetrics retrieves the shadow metrics associated with the Handler.
func (h *Handler) GetFlashlightMetrics() *metrics.Flashlight {
	return h.flashlightMetrics
}

// GetShadowLightsMetrics retrieves the shadow light metrics associated with the Handler.
func (h *Handler) GetShadowLightsMetrics() *metrics.ShadowLights {
	return h.shadowLightsMetrics
}

// GetSunCSM returns the Cascaded Shadow Map state for outdoor sunlight.
func (h *Handler) GetSunCSM() *metrics.SunCSM {
	return h.sunCSM
}

// GetAtmosphereFog returns the atmospheric horizon fog state.
func (h *Handler) GetAtmosphereFog() *metrics.AtmosphereFog {
	return h.atmosphereFog
}

// UpdateSunAndFog updates sun cascade matrices and far-plane-derived fog bounds for the active view.
func (h *Handler) UpdateSunAndFog(scaleX, scaleY float32, fs IFrameLights) {
	if h.sunCSM.IsEnabled() && !h.sunUserOverride {
		if fs.HasSceneDir() {
			h.sunCSM.SetDirectionGL(fs.GetSceneDir())
			h.sunCSM.SetColor(fs.GetSceneColorInt())
		}
	}
	zNear := h.mapMetrics.GetRoomZNear()
	zFar := h.mapMetrics.GetRoomZFar()
	h.sunCSM.Update(h.mapMetrics, scaleX, scaleY, zNear, zFar)
	h.atmosphereFog.UpdateZFar(zFar)
}

// SetSunEnabled toggles outdoor Sun + CSM shadow rendering and invalidates stale shadow atlas tiles.
func (h *Handler) SetSunEnabled(enabled bool) {
	h.sunCSM.SetEnabled(enabled)
	h.depth.InvalidateCache()
}

// SetSunDirection sets the outdoor directional sun travel ray in engine Z-up coordinates.
func (h *Handler) SetSunDirection(ex, ey, ez float32) {
	h.sunUserOverride = true
	h.sunCSM.SetDirectionEngine(ex, ey, ez)
}

// SetSunColor updates outdoor sun linear RGB radiance, intensity multiplier, and sky/ground fill ambient.
func (h *Handler) SetSunColor(r, g, b, intensity, skyR, skyG, skyB, groundR, groundG, groundB float32) {
	h.sunUserOverride = true
	h.sunCSM.SetColor(r, g, b, intensity)
	h.sunCSM.SetSkyAmbient(skyR, skyG, skyB, groundR, groundG, groundB)
}

// IsSunEnabled reports whether outdoor directional Sun + CSM shadows are enabled.
func (h *Handler) IsSunEnabled() bool {
	return h.sunCSM.IsEnabled()
}

// SetHorizonFogEnabled toggles atmospheric horizon fog.
func (h *Handler) SetHorizonFogEnabled(enabled bool) {
	if h.atmosphereFog != nil {
		h.atmosphereFog.SetEnabled(enabled)
	}
}

// IsHorizonFogEnabled reports whether atmospheric horizon fog is enabled.
func (h *Handler) IsHorizonFogEnabled() bool {
	return h.atmosphereFog != nil && h.atmosphereFog.IsEnabled()
}

// GetFlash retrieves the Flash instance associated with the Handler, providing access to its rendering and shading parameters.
func (h *Handler) GetFlash() *things.Flash {
	return h.flash
}

// GetMain returns the Main instance associated with the Handler.
func (h *Handler) GetMain() *Main {
	return h.main
}

// GetSky retrieves the Sky instance associated with the Handler.
func (h *Handler) GetSky() *Sky {
	return h.sky
}

// GetGeometry retrieves the Geometry instance configured for the Handler, used for geometry rendering in the graphics pipeline.
func (h *Handler) GetGeometry() *Geometry {
	return h.geometry
}

// GetSSAO retrieves the SSAO (Screen Space Ambient Occlusion) instance associated with the handler.
func (h *Handler) GetSSAO() *SSAO {
	return h.ssao
}

// GetBlur retrieves the Blur instance used for performing blur effects in the rendering pipeline.
func (h *Handler) GetBlur() *Blur {
	return h.blur
}

// GetDepth retrieves the depth object managed by the Handler.
func (h *Handler) GetDepth() *Depth {
	return h.depth
}

// GetLights retrieves the Lights instance associated with the Handler.
func (h *Handler) GetLights() *Lights {
	return h.lights
}

// GetShadowLight returns the ShadowLight instance associated with the Handler.
func (h *Handler) GetShadowLight() *ShadowLight {
	return h.shadowLight
}

// GetPost retrieves the Post object associated with the Handler.
func (h *Handler) GetPost() *Post {
	return h.post
}

// GetBloom returns the Bloom instance associated with the Handler.
func (h *Handler) GetBloom() *Bloom {
	return h.bloom
}

// GetOcclusion retrieves the Occlusion instance associated with the Handler.
func (h *Handler) GetOcclusion() *Occlusion {
	return h.occlusion
}

// GetAdditive returns the Additive instance associated with the Handler. It handles additive blending in rendering.
func (h *Handler) GetAdditive() *Additive {
	return h.additive
}

// GetLiquid returns the Liquid instance associated with the Handler, used for rendering liquid effects in a 3D context.
func (h *Handler) GetLiquid() *Liquid {
	return h.liquid
}

// GetDeferred returns the Deferred instance used for managing deferred rendering operations in the Handler.
func (h *Handler) GetDeferred() *Deferred {
	return h.deferred
}

// GetEmissiveIntensity returns the current emissive intensity value of the Handler.
func (h *Handler) GetEmissiveIntensity() float32 {
	return h.emissiveIntensity
}

// GetAoFactor returns the ambient occlusion factor, which influences the intensity of ambient occlusion effects.
func (h *Handler) GetAoFactor() float32 {
	return h.aoFactor
}

// GetExposure returns the current exposure value used in rendering calculations.
func (h *Handler) GetExposure() float32 {
	return h.exposure
}

// GetContrast returns the contrast value of the Handler.
func (h *Handler) GetContrast() float32 {
	return h.contrast
}

// GetSaturation retrieves the current saturation value used in the rendering process.
func (h *Handler) GetSaturation() float32 {
	return h.saturation
}

// GetBloomIntensity returns the current bloom intensity value as a float32.
func (h *Handler) GetBloomIntensity() float32 {
	return h.bloomIntensity
}

// GetBloomBlur retrieves the current level of blur applied to bloom effects as an integer value.
func (h *Handler) GetBloomBlur() int32 {
	return h.bloomBlur
}

// GetKernelSize returns the kernel size used for rendering operations within the handler.
func (h *Handler) GetKernelSize() int32 {
	return h.kernelSize
}

// GetNoiseTextureSize returns the size of the noise texture used in rendering.
func (h *Handler) GetNoiseTextureSize() int32 {
	return h.noiseTextureSize
}

// GetRadius returns the radius value associated with the Handler instance.
func (h *Handler) GetRadius() float32 {
	return h.radius
}

// GetBias returns the bias value used for certain rendering computations in the Handler.
func (h *Handler) GetBias() float32 {
	return h.bias
}

// GetHvPassages retrieves the hvPassage value associated with the Handler instance.
func (h *Handler) GetHvPassages() int32 {
	return h.hvPassages
}

// SetBoundingBoxDebug enables or disables bounding box debug rendering for occlusion.
func (h *Handler) SetBoundingBoxDebug(debug bool) {
	h.occlusion.SetDebug(debug)
}

// GetInternalPassages returns the value of the internalPassage field from the Handler.
func (h *Handler) GetInternalPassages() int32 {
	return h.internalPassages
}

// GetSize retrieves the framebuffer width and height as two int32 values.
func (h *Handler) GetSize() (int32, int32) {
	return h.fbW, h.fbH
}

// SetSize updates the framebuffer width and height if they differ from the current values and returns true on change.
func (h *Handler) SetSize(fbW, fbH int32) bool {
	if fbW != h.fbW || fbH != h.fbH {
		h.fbW = fbW
		h.fbH = fbH
		return true
	}
	return false
}
