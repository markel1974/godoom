package engine

import (
	"math"
	"testing"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/textures"
)

type mockRaycaster struct {
	wallDist float64
	hit      bool
}

func (m *mockRaycaster) QueryRaySolid(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist float64) (hitDist float64, nx, ny, nz float64, hit bool) {
	if m.hit && m.wallDist <= maxDist {
		return m.wallDist, 0, 0, 1, true
	}
	return 0, 0, 0, 1, false
}

type stubTexHandler struct {
	tex       *textures.Texture
	targetTex *textures.Texture
}

func (m *stubTexHandler) GetNames() []string { return []string{"WALL", "TARGET"} }
func (m *stubTexHandler) GetFrames(names []string) []*textures.Texture {
	if len(names) > 0 && names[0] == "TARGET" && m.targetTex != nil {
		return []*textures.Texture{m.targetTex}
	}
	return []*textures.Texture{m.tex}
}

func newTestEngineWorld(t *testing.T) *Engine {
	t.Helper()
	return newTestEngineWorldWithThings(t, nil)
}

func newTestEngineWorldWithThings(t *testing.T, buildThings func(wallMat, targetMat *config.Material) []*config.Thing) *Engine {
	t.Helper()
	wallTex := textures.NewTexture("WALL", 1, 4, 4, false)
	targetTex := textures.NewTexture("TARGET", 1, 16, 20, false)
	texH := &stubTexHandler{tex: wallTex, targetTex: targetTex}
	cal := config.NewConfigCalibration()
	mat := config.NewConfigMaterial("m", []string{"WALL"}, config.MaterialKindSolid)
	targetMat := config.NewConfigMaterial("t", []string{"TARGET"}, config.MaterialKindSolid)
	sec := config.NewConfigSector("0", 1.0, config.LightKindAmbient, 100)
	sec.FloorY = 0
	sec.CeilY = 200
	sec.Floor = mat
	sec.Ceil = mat
	sec.Segments = []*config.Segment{
		func() *config.Segment {
			s := config.NewConfigSegment("0", config.SegmentWall, geometry.XY{X: -500, Y: -500}, geometry.XY{X: 500, Y: -500})
			s.Middle = mat
			return s
		}(),
		func() *config.Segment {
			s := config.NewConfigSegment("0", config.SegmentWall, geometry.XY{X: 500, Y: -500}, geometry.XY{X: 500, Y: 500})
			s.Middle = mat
			return s
		}(),
		func() *config.Segment {
			s := config.NewConfigSegment("0", config.SegmentWall, geometry.XY{X: 500, Y: 500}, geometry.XY{X: -500, Y: 500})
			s.Middle = mat
			return s
		}(),
		func() *config.Segment {
			s := config.NewConfigSegment("0", config.SegmentWall, geometry.XY{X: -500, Y: 500}, geometry.XY{X: -500, Y: -500})
			s.Middle = mat
			return s
		}(),
	}
	p := config.NewConfigPlayer(geometry.XYZ{X: 0, Y: 0, Z: 40}, 0.0, 40, 1800, 2.5, 66.0)
	p.OnBind = func(config.IThingConfig) {}
	var extra []*config.Thing
	if buildThings != nil {
		extra = buildThings(mat, targetMat)
	}
	root := config.NewConfigRoot(cal, []*config.Sector{sec}, p, extra, geometry.XYZ{X: 1, Y: 1, Z: 1}, texH)
	en := NewEngine()
	if err := en.Setup(root); err != nil {
		t.Fatalf("engine setup failed: %v", err)
	}
	return en
}

func TestSpringArmOpenSpace(t *testing.T) {
	cfg := DefaultThirdPersonConfig()
	if cfg.Mode != CameraModeThirdPerson {
		t.Fatalf("expected DefaultThirdPersonConfig mode CameraModeThirdPerson, got %v", cfg.Mode)
	}
	cfg.TargetArmLength = 100.0
	cfg.PositionLagSpeed = 0.0 // Instantaneous for testing
	cfg.RotationLagSpeed = 0.0
	cfg.SocketOffset = geometry.XYZ{X: 0, Y: 0, Z: 0}
	cfg.TargetOffset = geometry.XYZ{X: 0, Y: 0, Z: 0}

	arm := NewSpringLimb(cfg)
	mock := &mockRaycaster{hit: false}

	// Player at (0, 0, 0) facing +X (yaw = 0, pitch = 0)
	arm.update(0.016, 0, 0, 0, 0, 0, 0, mock)
	camX, camY, camZ := arm.GetPos()
	yaw := arm.GetAngle()
	pitch := arm.GetPitch()

	// Since facing +X, backward boom goes along -X. Expected camX = -100.0
	if math.Abs(camX-(-100.0)) > 1e-4 {
		t.Fatalf("expected camX = -100.0, got %f", camX)
	}
	if math.Abs(camY) > 1e-4 || math.Abs(camZ) > 1e-4 {
		t.Fatalf("expected camY=0, camZ=0, got (%f, %f)", camY, camZ)
	}
	if yaw != 0.0 || pitch != 0.0 {
		t.Fatalf("expected yaw=0, pitch=0")
	}
	if arm.IsHitWall() {
		t.Fatalf("expected IsHitWall() to be false")
	}
}

func TestSpringArmAntiClipRetraction(t *testing.T) {
	cfg := DefaultThirdPersonConfig()
	cfg.TargetArmLength = 100.0
	cfg.MinArmLength = 15.0
	cfg.ProbeMargin = 5.0
	cfg.PositionLagSpeed = 10.0 // Lag is enabled, but retraction MUST be instant!
	cfg.SocketOffset = geometry.XYZ{X: 0, Y: 0, Z: 0}
	cfg.TargetOffset = geometry.XYZ{X: 0, Y: 0, Z: 0}

	arm := NewSpringLimb(cfg)

	// Wall behind player at distance 40.0 along -X
	mock := &mockRaycaster{
		hit:      true,
		wallDist: 40.0,
	}

	// First tick facing +X
	arm.update(0.016, 0, 0, 0, 0, 0, 0, mock)
	camX, _, _ := arm.GetPos()

	expectedDist := 40.0 - 5.0 // wallDist - ProbeMargin = 35.0
	expectedCamX := -expectedDist

	if math.Abs(camX-expectedCamX) > 1e-4 {
		t.Fatalf("expected instantaneous anti-clip retraction to %f, got %f", expectedCamX, camX)
	}
	if !arm.IsHitWall() {
		t.Fatalf("expected IsHitWall() to be true when obstructed")
	}
	if math.Abs(arm.GetCurrentDistance()-expectedDist) > 1e-4 {
		t.Fatalf("expected current distance %f, got %f", expectedDist, arm.GetCurrentDistance())
	}

	// When wall clears, arm should smoothly expand back towards 100.0, not jump immediately
	mock.hit = false
	arm.update(0.016, 0, 0, 0, 0, 0, 0, mock)
	camX2, _, _ := arm.GetPos()
	if camX2 >= -35.0 || camX2 <= -100.0 {
		t.Fatalf("expected smooth expansion between -35 and -100, got %f", camX2)
	}
}

func TestSpringArmVehicleModeSpeedStretchAndRoll(t *testing.T) {
	cfg := DefaultVehicleConfig()
	cfg.TargetArmLength = 200.0
	cfg.SpeedStretchFactor = 0.5
	cfg.PositionLagSpeed = 0.0
	cfg.RotationLagSpeed = 0.0

	arm := NewSpringLimb(cfg)
	mock := &mockRaycaster{hit: false}

	// At rest (speed = 0)
	arm.UpdateFromVehicle(0.016, geometry.XYZ{}, 0, 0, 0.12, 0, 0, 0, false, mock)
	if math.Abs(arm.GetCurrentDistance()-200.0) > 1e-4 {
		t.Fatalf("expected rest arm length 200, got %f", arm.GetCurrentDistance())
	}
	if math.Abs(arm.GetRoll()-0.12) > 1e-6 {
		t.Fatalf("expected vehicle roll 0.12, got %f", arm.GetRoll())
	}

	// At high speed 100.0 -> desired arm length = 200.0 + 100.0 * 0.5 = 250.0
	arm.UpdateFromVehicle(0.016, geometry.XYZ{}, 0, 0, -0.05, 100.0, 0, 0, false, mock)
	if math.Abs(arm.GetCurrentDistance()-250.0) > 1e-4 {
		t.Fatalf("expected stretched arm length 250, got %f", arm.GetCurrentDistance())
	}
	if math.Abs(arm.GetRoll()-(-0.05)) > 1e-6 {
		t.Fatalf("expected vehicle roll -0.05, got %f", arm.GetRoll())
	}
}

func TestViewMatrixFirstPersonVerticalMouseAndRaycaster(t *testing.T) {
	en := newTestEngineWorld(t)
	vi := en.GetViewMatrix()
	if vi.raycaster == nil {
		t.Fatalf("expected Engine.Setup to wire volumes raycaster into ViewMatrix")
	}

	pl := en.GetPlayer()
	pl.SetPitchOptions(-1.5, 1.5, 0.01)

	// SetPitch subtracts y*sens: negative input yields positive player pitch (looking down: -pitch < 0).
	pl.SetPitch(-30.0)
	en.Compute()
	if got, want := vi.GetPitch(), pl.GetPitch(); math.Abs(got-want) > 1e-9 || got <= 0.0 {
		t.Fatalf("expected positive pitch %v, got %v", want, got)
	}

	// Positive input subtracts 0.70 -> -0.40 (looking up: -pitch > 0).
	pl.SetPitch(70.0)
	en.Compute()
	if got, want := vi.GetPitch(), pl.GetPitch(); math.Abs(got-want) > 1e-9 || got >= 0.0 {
		t.Fatalf("expected negative pitch %v, got %v", want, got)
	}

	// Custom first-person config with zero PitchMin/PitchMax must still pass through player pitch.
	vi.arm = NewSpringLimb(&SpringLimbConfig{Mode: CameraModeFirstPerson})
	vi.Update(pl)
	if got, want := vi.GetPitch(), pl.GetPitch(); math.Abs(got-want) > 1e-9 {
		t.Fatalf("expected zero-limit first-person config to preserve pitch %v, got %v", want, got)
	}
}

func TestViewMatrixThirdPersonPitchBoomSignAndLagDt(t *testing.T) {
	en := newTestEngineWorld(t)
	vi := en.GetViewMatrix()
	pl := en.GetPlayer()
	pl.SetPitchOptions(-1.5, 1.5, 0.01)

	cfg := DefaultThirdPersonConfig()
	cfg.PositionLagSpeed = 0.0
	cfg.RotationLagSpeed = 0.0
	cfg.SocketOffset = geometry.XYZ{}
	cfg.TargetOffset = geometry.XYZ{X: 0, Y: 0, Z: 40.0}
	vi.arm = NewSpringLimb(cfg)

	ent := pl.GetEntity()
	_, _, entZ := ent.GetCenter()
	feetZ := entZ - ent.GetDepth()*0.5
	pivotZ := feetZ + cfg.TargetOffset.Z

	// Look up: SetPitch(+40) -> player.GetPitch() == -0.4 (-vi.GetPitch() > 0) -> camera drops below pivotZ along -fwdZ.
	pl.SetPitch(40.0)
	vi.Update(pl)
	_, _, camUpZ := vi.GetView()
	if camUpZ >= pivotZ {
		t.Fatalf("looking up should place 3rd-person camera below pivotZ (%v), got %v", pivotZ, camUpZ)
	}
	if vi.GetRoll() != 0.0 {
		t.Fatalf("expected 3rd-person roll reset to 0, got %v", vi.GetRoll())
	}

	// Look down: SetPitch(-80) -> player.GetPitch() == +0.4 (-vi.GetPitch() < 0) -> camera rises above pivotZ along -fwdZ.
	pl.SetPitch(-80.0)
	vi.Update(pl)
	_, _, camDownZ := vi.GetView()
	if camDownZ <= pivotZ {
		t.Fatalf("looking down should place 3rd-person camera above pivotZ (%v), got %v", pivotZ, camDownZ)
	}

	// Verify ViewMatrix.Update passes dt > 0 (not integer 1/60 == 0) so rotation lag actually interpolates.
	lagCfg := DefaultThirdPersonConfig()
	lagCfg.RotationLagSpeed = 10.0
	vi.arm = NewSpringLimb(lagCfg)
	pl.SetPitchOptions(-1.5, 1.5, 0.01)
	vi.Update(pl) // Initializes initialized=true at current pitch
	startPitch := vi.GetPitch()
	pl.SetPitch(-50.0)
	targetPitch := geometry.ClampF(pl.GetPitch(), lagCfg.PitchMin, lagCfg.PitchMax)
	vi.Update(pl)
	midPitch := vi.GetPitch()
	if midPitch == startPitch || midPitch == targetPitch {
		t.Fatalf("expected rotation lag to interpolate strictly between %v and %v, got %v (dt bug?)", startPitch, targetPitch, midPitch)
	}
}

func TestSpringArmZeroAllocs(t *testing.T) {
	en := newTestEngineWorld(t)
	pl := en.GetPlayer()

	cfg := DefaultThirdPersonConfig()
	arm := NewSpringLimb(cfg)
	mock := &mockRaycaster{hit: true, wallDist: 50.0}

	// Warmup
	arm.update(0.016, 0, 0, 0, 0.5, 0.2, 10.0, mock)
	allocsUpdate := testing.AllocsPerRun(100, func() {
		arm.update(0.016, 0, 0, 0, 0.5, 0.2, 10.0, mock)
	})
	if allocsUpdate != 0 {
		t.Fatalf("expected 0 allocations in SpringLimb.update, got %v", allocsUpdate)
	}

	fpArm := NewSpringLimb(DefaultFirstPersonConfig())
	fpArm.UpdateFromPlayer(0.016, pl, mock)
	allocsFP := testing.AllocsPerRun(100, func() {
		fpArm.UpdateFromPlayer(0.016, pl, mock)
	})
	if allocsFP != 0 {
		t.Fatalf("expected 0 allocations in first-person UpdateFromPlayer, got %v", allocsFP)
	}
}

func TestViewMatrixToggleArmsAndPresets(t *testing.T) {
	en := newTestEngineWorld(t)
	vi := en.GetViewMatrix()
	pl := en.GetPlayer()
	px, py, _ := pl.GetEntity().GetCenter()

	if got := len(vi.arms); got != 7 {
		t.Fatalf("expected 7 classic preset arms (sniper excluded), got %d", got)
	}
	if vi.arm.cfg.Mode != CameraModeFirstPerson {
		t.Fatalf("expected initial arm to be first-person")
	}

	// Walk through every classic preset, verify sniper never appears in ToggleArm, and confirm wraparound.
	sawTopDown := false
	sawFrontCam := false
	for step := 0; step < len(vi.arms); step++ {
		for f := 0; f < 60; f++ {
			en.Compute()
		}
		if vi.IsSniper() {
			t.Fatalf("classic ToggleArm cycle must never enter sniper mode (step=%d)", step)
		}
		cfg := vi.arm.cfg
		if cfg.PitchOffset > 0.5 {
			// Top-down isometric preset must orbit well above player and tilt downward while staying below ceiling.
			_, _, camZ := vi.GetView()
			if camZ <= cfg.TargetOffset.Z+80.0 || camZ >= 200.0 || vi.GetPitch() <= 0.60 {
				t.Fatalf("expected elevated downward top-down view, got camZ=%v pitch=%v", camZ, vi.GetPitch())
			}
			sawTopDown = true
		}
		if math.Abs(cfg.YawOffset-math.Pi) < 1e-6 {
			// Front showcase cam cuts to front (+X when player yaw == 0) looking back (pi).
			camX, _, _ := vi.GetView()
			if camX <= px+30.0 || math.Abs(vi.GetAngle()-math.Pi) > 1e-4 {
				t.Fatalf("expected front cam ahead of px=%v with yaw=pi, got camX=%v yaw=%v (py=%v)", px, camX, vi.GetAngle(), py)
			}
			sawFrontCam = true
		}
		vi.ToggleArm()
	}
	if !sawTopDown || !sawFrontCam {
		t.Fatalf("expected cycle to visit TopDown (%v) and FrontCam (%v)", sawTopDown, sawFrontCam)
	}
	if vi.arm.cfg.Mode != CameraModeFirstPerson {
		t.Fatalf("expected wraparound back to first-person, got mode %v", vi.arm.cfg.Mode)
	}
}

func TestViewMatrixSniperModeZoomAndToggle(t *testing.T) {
	en := newTestEngineWorld(t)
	vi := en.GetViewMatrix()

	// Switch once from first-person -> OverShoulder (index 1, never Sniper).
	vi.ToggleArm()
	en.Compute()

	if vi.IsSniper() || math.Abs(vi.GetSensitivityScale()-1.0) > 1e-9 || vi.arm.cfg.Mode != CameraModeThirdPerson {
		t.Fatalf("expected OverShoulder 3rd-person baseline before ToggleSniper")
	}

	// Quick-toggle directly into sniper from over-the-shoulder: smooth zoom ramp (not instant jump).
	vi.ToggleSniper()
	if !vi.IsSniper() || vi.GetSensitivityScale() >= 0.5 {
		t.Fatalf("expected ToggleSniper to activate sniper arm with dampened sensitivity")
	}
	en.Compute()
	midZoom := vi.GetZoom()
	if midZoom <= 1.0 || midZoom >= 4.0 {
		t.Fatalf("expected smooth sniper zoom-in between 1.0 and 4.0, got %v", midZoom)
	}
	for f := 0; f < 60; f++ {
		en.Compute()
	}
	if vi.GetZoom() < 3.95 {
		t.Fatalf("expected sniper zoom settled near 4.0, got %v", vi.GetZoom())
	}

	// Second ToggleSniper returns directly to OverShoulder (not FirstPerson) and un-zooms smoothly.
	vi.ToggleSniper()
	if vi.IsSniper() || vi.arm.cfg.Mode != CameraModeThirdPerson {
		t.Fatalf("expected ToggleSniper exit back to OverShoulder arm, got mode=%v isSniper=%v", vi.arm.cfg.Mode, vi.IsSniper())
	}
	en.Compute()
	midOutZoom := vi.GetZoom()
	if midOutZoom >= 3.95 || midOutZoom <= 1.0 {
		t.Fatalf("expected smooth sniper un-zoom between 1.0 and 4.0, got %v", midOutZoom)
	}
	for f := 0; f < 60; f++ {
		en.Compute()
	}
	if math.Abs(vi.GetZoom()-1.0) > 0.02 {
		t.Fatalf("expected zoom settled back near 1.0, got %v", vi.GetZoom())
	}

	// Re-entering sniper a second time must also smoothly zoom from 1.0 (not snap straight to 4.0).
	vi.ToggleSniper()
	en.Compute()
	if reZoom := vi.GetZoom(); reZoom <= 1.0 || reZoom >= 4.0 {
		t.Fatalf("expected smooth sniper re-entry zoom between 1.0 and 4.0, got %v", reZoom)
	}

	// ToggleArm while in sniper cleanly exits sniper to the next classic preset (index 2: ThirdPerson).
	vi.ToggleArm()
	if vi.IsSniper() || vi.armsIdx != 2 {
		t.Fatalf("expected ToggleArm from sniper to exit to armsIdx=2, got isSniper=%v armsIdx=%d", vi.IsSniper(), vi.armsIdx)
	}
}

func TestViewMatrixThirdPersonAimAlignment(t *testing.T) {
	// Target sits along the right-shoulder crosshair line (Y = -15) at X = 160, well outside unaligned FPS eye ray (Y = 0).
	var targetHit bool
	var hitDirY float64
	var targetCfg *config.Thing

	en := newTestEngineWorldWithThings(t, func(_, targetMat *config.Material) []*config.Thing {
		// Player is centered at Y=2.5, feet Z=40 -> OverShoulder camera ray sits at Y=-12.5, Z=88.
		// Target sprite uses 16x20 texture centered around (168, -12.5, 88), cleanly off player's unaligned Y=2.5 ray.
		targetCfg = config.NewConfigItem("target_box", geometry.XYZ{X: 160, Y: -20.5, Z: 78}, 0, 10, 0)
		targetCfg.Radius = 8
		targetCfg.Height = 20
		targetCfg.Sprite = config.NewConfigSprite(targetMat)
		targetCfg.OnBind = func(config.IThingConfig) {}
		targetCfg.OnCollision = func(config.IThingConfig, float64) {}
		targetCfg.OnImpact = func(_ config.IThingConfig, _ string, _ float64, _ float64, _, dy, _ float64) {
			targetHit = true
			hitDirY = dy
		}
		return []*config.Thing{targetCfg}
	})

	vi := en.GetViewMatrix()
	pl := en.GetPlayer()

	// Switch to OverShoulder (index 1, SocketOffset.X = 15 -> right-shoulder camera at Y = -12.5 when yaw = 0).
	vi.ToggleArm() // OverShoulder
	for f := 0; f < 60; f++ {
		en.Compute()
	}

	target, ok := vi.ComputeAimTarget(pl, en.GetVolumes(), en.GetThings(), DefaultAimMaxDistance)
	if !ok {
		t.Fatalf("expected valid reticle aim target in OverShoulder mode")
	}
	if math.Abs(target.Y-(-12.5)) > 1.0 || math.Abs(target.X-160.0) > 15.0 {
		t.Fatalf("expected camera aim point on target around (160, -12.5, 88), got %+v", target)
	}

	// Player.Fire must automatically converge onto the right-shoulder target via Engine's aimResolver.
	if !pl.Fire("gun") {
		t.Fatalf("expected Player.Fire to discharge")
	}
	if !targetHit {
		t.Fatalf("expected aligned 3rd-person Player.Fire ray to hit off-center reticle target at Y=-12.5")
	}
	if hitDirY >= -0.05 {
		t.Fatalf("expected convergent bullet dirY toward Y=-12.5 (< -0.05), got %v", hitDirY)
	}

	// In FrontCam (looking back toward player), ComputeAimTarget must return false so firing keeps player heading.
	for !math.IsNaN(vi.arm.cfg.YawOffset) && math.Abs(vi.arm.cfg.YawOffset-math.Pi) > 1e-6 {
		vi.ToggleArm()
	}
	en.Compute()
	if _, frontOk := vi.ComputeAimTarget(pl, en.GetVolumes(), en.GetThings(), DefaultAimMaxDistance); frontOk {
		t.Fatalf("expected ComputeAimTarget to fall back (ok=false) in reverse FrontCam")
	}
}

func TestSpringArmSocketWallClamp(t *testing.T) {
	cfg := DefaultOverShoulderConfig()
	cfg.TargetArmLength = 0.0
	cfg.PositionLagSpeed = 0.0
	cfg.RotationLagSpeed = 0.0
	cfg.TargetOffset = geometry.XYZ{}
	cfg.SocketOffset = geometry.XYZ{X: 16.0, Y: 0.0, Z: 0.0}
	cfg.ProbeMargin = 4.0

	arm := NewSpringLimb(cfg)
	// Lateral wall at distance 8.0 along right vector (yaw=0 -> right=(0,-1,0)).
	mock := &mockRaycaster{hit: true, wallDist: 8.0}
	arm.update(0.016, 0, 0, 0, 0, 0, 0, mock)
	_, camY, _ := arm.GetPos()
	if math.Abs(camY-(-4.0)) > 1e-4 {
		t.Fatalf("expected socket shoulder offset clamped to -4.0 inside corridor wall, got %f", camY)
	}
}
