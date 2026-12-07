package open_gl

import (
	"math"
	"time"

	"github.com/markel1974/godoom/mr_tech/engine"
	"github.com/markel1974/godoom/mr_tech/model"
	"github.com/markel1974/godoom/mr_tech/model/things"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/api"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/builder"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/gpu/draws"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/gpu/queries"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/gpu/vramtex"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/metrics"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/shaders"
)

// RenderOpenGL encapsulates rendering logic using the OpenGL API.
type RenderOpenGL struct {
	ctx    api.IContext
	engine *engine.Engine
	player *things.Player
	vi     *engine.ViewMatrix
	tex    *vramtex.Textures

	builder     *builder.Builder
	enableClear bool

	flash                  *things.Flash
	container              []IShader
	enableShadows          bool
	enableBoundingBoxDebug bool

	mapMetrics          *metrics.Map
	handMetrics         *metrics.Map
	flashlightMetrics   *metrics.Flashlight
	shadowLightsMetrics *metrics.ShadowLights

	handler    *shaders.Handler
	main       *shaders.Main
	sky        *shaders.Sky
	geometry   *shaders.Geometry
	ssao       *shaders.SSAO
	blur       *shaders.Blur
	depth      *shaders.Depth
	lights     *shaders.Lights
	flashlight *shaders.ShadowLight
	post       *shaders.Post
	bloom      *shaders.Bloom
	occlusion  *shaders.Occlusion
	additive   *shaders.Additive
	liquid     *shaders.Liquid
	deferred   *shaders.Deferred

	cal        *model.Calibration
	width      int32
	height     int32
	baseScaleX float32
	baseScaleY float32

	dcOpaque      *draws.DrawCommandsRender
	dcAdditive    *draws.DrawCommandsRender
	dcLiquid      *draws.DrawCommandsRender
	dcTransparent *draws.DrawCommandsRender
	hwOcc         *queries.OcclusionHW

	gpuProfiler *queries.GpuProfiler
	renderScale float64

	// Vehicle control state.
	inVehicle      bool
	currentVehicle *things.Vehicle
	freeLookYaw    float64
	freeLookPitch  float64
	useFreeLook    bool
}

// NewRender initializes a new OpenGL rendering instance with the given context and dimensions.
func NewRender(ctx api.IContext) *RenderOpenGL {
	r := &RenderOpenGL{
		ctx:         ctx,
		engine:      nil,
		player:      nil,
		enableClear: false,
	}
	return r
}

// Setup initializes the RenderOpenGL instance by linking it to the provided engine and setting up the rendering context.
func (w *RenderOpenGL) Setup(en *engine.Engine) error {
	w.engine = en
	w.vi = en.GetViewMatrix()
	w.player = en.GetPlayer()
	if err := w.ctx.Setup(w); err != nil {
		return err
	}
	return nil
}

// Start initializes the rendering process by invoking the context's Start method with RenderStart.
func (w *RenderOpenGL) Start() {
	w.ctx.Start()
}

// RenderPrepare initializes shaders, textures, and builder components required for rendering and configures global settings.
func (w *RenderOpenGL) RenderPrepare() error {
	cal := w.engine.GetCalibration()
	w.tex = vramtex.NewTextures(w.ctx, cal.TextureNearest, cal.TextureAnisotropic, cal.TextureMipMap)
	if err := w.tex.Setup(); err != nil {
		return err
	}
	w.player.SetPitchOptions(-1.5, 1.5, 0.01)
	w.builder = builder.NewBuilder(w.ctx, w.tex, cal, w.player)
	w.dcOpaque = w.builder.GetDrawCommandsOpaque()

	w.dcAdditive = w.builder.GetDrawCommandsAdditive()
	w.dcLiquid = w.builder.GetDrawCommandsLiquid()
	w.dcTransparent = w.builder.GetDrawCommandsTransparent()
	w.hwOcc = w.builder.GetHWOcclusion()
	w.flash = w.player.GetFlash()
	w.cal = cal
	vStride := w.builder.GetVerticesStride()
	lStride := w.builder.GetLightsStride()
	a := &Assets{}
	w.ctx.Enable(api.MULTISAMPLE)
	//w.ctx.Enable(gl_api.SAMPLE_ALPHA_TO_COVERAGE)
	w.handler = shaders.NewHandler(vStride, lStride)
	if err := w.handler.Setup(w.ctx, w.tex, cal, w.flash, 0, 0); err != nil {
		return err
	}
	w.gpuProfiler = w.handler.GetProfiler()
	w.renderScale = cal.RenderScale
	if w.renderScale <= 0 {
		w.renderScale = 1.0
	}
	//w.dcOpaque.SetProfiler(w.gpuProfiler)
	w.mapMetrics = w.handler.GetMapMetrics()
	w.handMetrics = w.handler.GetHandMetrics()
	w.flashlightMetrics = w.handler.GetFlashlightMetrics()
	w.shadowLightsMetrics = w.handler.GetShadowLightsMetrics()
	w.main = w.handler.GetMain()
	w.sky = w.handler.GetSky()
	w.geometry = w.handler.GetGeometry()
	w.ssao = w.handler.GetSSAO()
	w.blur = w.handler.GetBlur()
	w.depth = w.handler.GetDepth()
	w.lights = w.handler.GetLights()
	w.flashlight = w.handler.GetShadowLight()
	w.post = w.handler.GetPost()
	w.bloom = w.handler.GetBloom()
	w.occlusion = w.handler.GetOcclusion()
	w.additive = w.handler.GetAdditive()
	w.liquid = w.handler.GetLiquid()
	w.enableShadows = false
	w.enableBoundingBoxDebug = false
	w.container = append(w.container, w.main, w.sky, w.depth, w.lights, w.post, w.bloom, w.ssao, w.occlusion, w.additive, w.liquid)
	w.SetShadowsEnabled(w.cal.EnableShadows)

	for _, s := range w.container {
		if err := s.Compile(a); err != nil {
			return err
		}
	}
	for _, s := range w.container {
		if err := s.Init(); err != nil {
			return err
		}
	}
	for _, s := range w.container {
		if err := s.SetupSamplers(); err != nil {
			return err
		}
	}

	textures := w.engine.GetTextures()

	if err := w.tex.Prepare(); err != nil {
		return err
	}
	for _, id := range textures.GetNames() {
		w.tex.Add(textures.GetFrames([]string{id}))
	}
	if err := w.tex.Commit(); err != nil {
		return err
	}

	w.tex.UploadEnvironment(w.engine.GetEnvMaps())
	envMaxLod := w.tex.GetEnvMapMaxLod()
	w.main.SetEnvMaxLod(envMaxLod)
	w.liquid.SetEnvMapState(w.tex.GetEnvMapTexture() != 0, envMaxLod)
	w.tex.UploadLightmaps(w.engine.GetLightmaps())
	return nil
}

// RenderAdvance advances the engine's fixed-timestep accumulator by the given
// real-time delta, running the appropriate number of fixed physics substeps.
// The engine owns the accumulator, so the render loop no longer needs to count
// cycles: it simply hands over the elapsed wall time and the engine decides how
// many fixed steps to run (clamped by MaxSubSteps). This decouples the physics
// timestep from the render frame rate.
func (w *RenderOpenGL) RenderAdvance(delta time.Duration) {
	w.engine.ComputeWithDelta(delta)
}

// RenderStart initializes and executes the rendering process for the current frame with specified framebuffer dimensions.
func (w *RenderOpenGL) RenderStart(fbInW int, fbInH int, winW int, winH int) {
	fbW := int32(float64(fbInW) * w.renderScale)
	fbH := int32(float64(fbInH) * w.renderScale)

	// Post-Sync ViewMatrix
	w.player.SetVisible(!w.vi.IsFirstPerson() && !w.vi.IsSniper())

	w.builder.Compute(fbW, fbH, w.vi, w.engine)

	if w.handler.SetSize(fbW, fbH) {
		w.baseScaleX, w.baseScaleY = w.mapMetrics.GetScale3d(fbW, fbH, float32(w.cal.AspectRatio), float32(w.cal.FovVerticalDegrees))
		w.flashlightMetrics.Rebuild(fbW, fbH)
	}
	zoom := float32(w.vi.GetZoom())
	if zoom <= 0 {
		zoom = 1.0
	}
	scaleX := w.baseScaleX * zoom
	scaleY := w.baseScaleY * zoom

	w.post.EnsureAllocated()

	w.tex.BindBuckets()

	roomCX, roomCY, roomCZ := w.player.GetEntity().GetCenter()

	w.mapMetrics.SetCenterSnapped(float32(roomCX), float32(roomCY), float32(roomCZ), w.depth.GetRoomTileRes())

	w.mapMetrics.Update(w.vi, scaleX, scaleY)

	w.handMetrics.UpdateFromPlayer(w.player, scaleX, scaleY)

	w.handler.UpdateSunAndFog(scaleX, scaleY, w.builder.GetFrameLights())

	flashRawX, flashRawY, flashSensitivity := w.vi.GetSway32()

	flashOffsetX, flashOffsetY := resolveFlashOrigin(w.engine.GetVolumes(), w.handMetrics, flashRawX, flashRawY)

	w.flashlightMetrics.UpdateWithHand(w.mapMetrics, w.handMetrics, flashOffsetX, flashOffsetY, flashRawX, flashRawY, flashSensitivity)

	shadowLights, shadowLightsCount := w.builder.GetShadowLights()

	w.shadowLightsMetrics.Update(shadowLights, uint32(shadowLightsCount))

	// RENDER START HERE
	w.depth.Prepare()

	if w.enableShadows {
		w.builder.ComputeShadows(w.engine, w.depth)
	}

	vert, vertSize, _, indices, indexSize, _ := w.builder.GetVertices()
	staticVertBytes, staticIdxBytes, staticGen, frameGen := w.builder.GetUploadHints()
	// MAIN PREPARE (VBO and EBO)
	w.main.PrepareFrame(vert, vertSize, staticVertBytes, indices, indexSize, staticIdxBytes, staticGen, frameGen)
	// LIGHTS PREPARE (UBO)
	lights, lightSize, lightsCount := w.builder.GetLights()
	w.lights.Prepare(lights, lightSize, lightsCount)
	// OMBRE
	w.depth.RenderWithTiles(w.dcOpaque, w.builder.GetShadowTiles())
	// MAIN OPAQUE (Z-Prepass + Single-Pass Forward with Early-Z)
	w.main.Render(w.dcOpaque, float32(w.vi.GetLightIntensity()), flashOffsetX, flashOffsetY, flashSensitivity)
	// HW OCCLUSION
	if w.hwOcc.HasDrawTests() {
		w.occlusion.Render(w.hwOcc.Render)
	}

	w.sky.Render(w.builder.GetSkyMaterial())

	// MAIN LIQUID (Refraction & Depth Fog)
	if w.dcLiquid.HasCommands() {
		// Ensure diffuse texture buckets 0..3 are bound before rendering liquid
		w.tex.BindBuckets()
		// Resolve MSAA color & depth buffers so liquid refracts the clean opaque background
		// without feedback-loop darkening from previous frame's water.
		// The brightness channel is consumed only by bloom (resolved later in post.Prepare).
		w.post.ResolveMSAA(fbW, fbH, shaders.ResolveColor|shaders.ResolveDepth)
		w.liquid.RenderDC(w.dcLiquid)
	}
	// MAIN TRANSPARENT (Back-to-Front Sorted Translucent Pass)
	if w.dcTransparent.HasCommands() {
		w.tex.BindBuckets()
		w.main.RenderTransparent(w.dcTransparent, float32(w.vi.GetLightIntensity()), flashOffsetX, flashOffsetY, flashSensitivity)
	}
	// MAIN ADDITIVE
	if w.dcAdditive.HasCommands() {
		w.additive.RenderDC(w.dcAdditive)
	}

	// MSAA resolution
	w.post.Prepare()
	useBloom := w.cal.EnableBloom
	if useBloom {
		w.bloom.Render()
	}
	// POST
	w.post.Render(int32(winW), int32(winH), useBloom)
}

// RenderToggleShadows toggles the shadow rendering state in the shaders, enabling or disabling shadows dynamically.
func (w *RenderOpenGL) RenderToggleShadows() {
	w.SetShadowsEnabled(!w.enableShadows)
}

// RenderToggleBoundingBoxDebug toggles bounding box debug rendering on or off.
func (w *RenderOpenGL) RenderToggleBoundingBoxDebug() {
	w.SetBoundingBoxDebug(!w.enableBoundingBoxDebug)
}

// RenderEnableClear sets the enableClear flag to true, indicating that the rendering system should clear buffers.
func (w *RenderOpenGL) RenderEnableClear() {
	w.enableClear = true
}

// RenderPlayerThrow triggers the player to throw a predefined object with a set velocity and default throwable index.
func (w *RenderOpenGL) RenderPlayerThrow() {
	const throwableIndex = 2
	w.player.Throw(throwableIndex, 300)
}

// RenderPlayerFire triggers the player to fire their weapon, using the "gun" identifier as the weapon type.
func (w *RenderOpenGL) RenderPlayerFire() {
	w.player.Fire("gun")
}

// RenderPlayerUse triggers interactive Use/activation along the player's view ray.
func (w *RenderOpenGL) RenderPlayerUse() {
	w.player.Use()
}

// RenderPlayerDuckingToggle toggles the player's ducking state through the player's SetDucking method.
func (w *RenderOpenGL) RenderPlayerDuckingToggle() { w.player.SetDucking() }

// RenderPlayerJump triggers the player's jump action with the option for a multi-jump when the multi flag is true.
func (w *RenderOpenGL) RenderPlayerJump(multi bool) { w.player.SetJump(multi) }

// RenderPlayerMoves updates the player's movement based on impulse and directional input flags (up, down, left, right).
func (w *RenderOpenGL) RenderPlayerMoves(impulse float64, up bool, down bool, left bool, right bool) {
	w.player.Move(impulse, up, down, right, left)
}

// RenderPlayerMouseMove adjusts the player's view angle and pitch based on mouse movement values within defined thresholds.
func (w *RenderOpenGL) RenderPlayerMouseMove(mouseX float64, mouseY float64) {
	const offset = 10
	if mouseX > offset {
		mouseX = offset
	} else if mouseX < -offset {
		mouseX = -offset
	}
	if mouseY > offset {
		mouseY = offset
	} else if mouseY < -offset {
		mouseY = -offset
	}

	// If in vehicle, use freeLook instead of player movement.
	if w.currentVehicle != nil {
		w.freeLookYaw -= mouseX * 0.03
		w.freeLookPitch += mouseY * 0.03
		// Clamp pitch to reasonable range.
		if w.freeLookPitch > 1.5 {
			w.freeLookPitch = 1.5
		} else if w.freeLookPitch < -1.5 {
			w.freeLookPitch = -1.5
		}
		w.useFreeLook = true
		return
	}

	sensScale := w.vi.GetSensitivityScale()
	w.player.AddAngle(-mouseX * 0.03 * sensScale)
	w.player.SetPitch(mouseY * sensScale)
}

// RenderToggleSniper toggles precision sniper scope mode on or off in the view matrix.
func (w *RenderOpenGL) RenderToggleSniper() {
	w.vi.ToggleSniper()
}

// RenderIncreaseFlashFactor increases the flash intensity factor for the player's flashlight component.
func (w *RenderOpenGL) RenderIncreaseFlashFactor() {
	w.player.GetFlash().IncreaseFlashFactor()
}

// RenderDecreaseFlashFactor decreases the player's flashlight intensity by reducing the flash factor.
func (w *RenderOpenGL) RenderDecreaseFlashFactor() {
	w.player.GetFlash().DecreaseFlashFactor()
}

// RenderToggleArm toggles the arm display state in the view matrix.
func (w *RenderOpenGL) RenderToggleArm() {
	w.vi.ToggleArm()
}

// SetShadowsEnabled controls the global shadow rendering state by enabling or disabling shadows for all relevant shaders.
func (w *RenderOpenGL) SetShadowsEnabled(shadows bool) {
	w.enableShadows = shadows
	w.main.SetShadowsEnabled(w.enableShadows)
	w.flashlight.SetShadowsEnabled(w.enableShadows)
	w.lights.SetShadowsEnabled(w.enableShadows)
	w.depth.SetShadowsEnabled(w.enableShadows)
}

// SetBoundingBoxDebug enables or disables bounding box debug rendering.
func (w *RenderOpenGL) SetBoundingBoxDebug(debug bool) {
	w.enableBoundingBoxDebug = debug
	w.hwOcc.SetDebug(debug)
	w.handler.SetBoundingBoxDebug(w.enableBoundingBoxDebug)
}

// SetSunEnabled enables or disables outdoor directional sunlight and 4-cascade CSM shadows.
func (w *RenderOpenGL) SetSunEnabled(enabled bool) {
	w.handler.SetSunEnabled(enabled)
	w.builder.SetSuppressDirectionalForCSM(enabled)
}

// SetSunDirection sets the outdoor directional sun travel ray in engine Z-up coordinates.
func (w *RenderOpenGL) SetSunDirection(ex, ey, ez float32) {
	w.handler.SetSunDirection(ex, ey, ez)
}

// SetSunColor updates outdoor sun linear RGB radiance, intensity multiplier, and sky/ground fill ambient.
func (w *RenderOpenGL) SetSunColor(r, g, b, intensity, skyR, skyG, skyB, groundR, groundG, groundB float32) {
	w.handler.SetSunColor(r, g, b, intensity, skyR, skyG, skyB, groundR, groundG, groundB)
}

// SetHorizonFogEnabled enables or disables global atmospheric distance/horizon fog.
func (w *RenderOpenGL) SetHorizonFogEnabled(enabled bool) {
	w.handler.SetHorizonFogEnabled(enabled)
}

// SetHorizonFog configures horizon fog colors, distance bounds, density, and sun in-scattering at runtime.
func (w *RenderOpenGL) SetHorizonFog(r, g, b, sunR, sunG, sunB, start, end, density, scatter float32) {
	if w.handler != nil {
		if fog := w.handler.GetAtmosphereFog(); fog != nil {
			fog.SetColors(r, g, b, sunR, sunG, sunB)
			fog.SetRange(start, end, density, scatter)
		}
	}
}

// resolveFlashOrigin clamps a flash offset to keep its origin in front of obstructing solid geometry.
func resolveFlashOrigin(raycaster *model.Volumes, mapMetrics *metrics.Map, flashX, flashY float32) (float32, float32) {
	inv0, inv1, inv2, inv4, inv5, inv6, inv12, inv13, inv14 := mapMetrics.GetOrigin()

	offGLX := flashX*inv0 + flashY*inv4
	offGLY := flashX*inv1 + flashY*inv5
	offGLZ := flashX*inv2 + flashY*inv6
	dirEngX := float64(offGLX)
	dirEngY := -float64(offGLZ)
	dirEngZ := float64(offGLY)
	offLen := math.Sqrt(dirEngX*dirEngX + dirEngY*dirEngY + dirEngZ*dirEngZ)
	if offLen <= 1e-4 {
		return flashX, flashY
	}
	eyeX := float64(inv12)
	eyeY := -float64(inv14)
	eyeZ := float64(inv13)
	const wallClearance = 4.0
	hitDist, _, _, _, hit := raycaster.QueryRaySolid(eyeX, eyeY, eyeZ, dirEngX/offLen, dirEngY/offLen, dirEngZ/offLen, offLen+wallClearance)
	if !hit {
		return flashX, flashY
	}
	safeDist := hitDist - wallClearance
	if safeDist < 0 {
		safeDist = 0
	}
	if safeDist >= offLen {
		return flashX, flashY
	}
	scale := float32(safeDist / offLen)
	return flashX * scale, flashY * scale
}
