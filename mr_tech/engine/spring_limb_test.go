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
	tex *textures.Texture
}

func (m *stubTexHandler) GetNames() []string { return []string{"WALL"} }
func (m *stubTexHandler) GetFrames(_ []string) []*textures.Texture {
	return []*textures.Texture{m.tex}
}

func newTestEngineWorld(t *testing.T) *Engine {
	t.Helper()
	wallTex := textures.NewTexture("WALL", 1, 4, 4, false)
	texH := &stubTexHandler{tex: wallTex}
	cal := config.NewConfigCalibration()
	mat := config.NewConfigMaterial("m", []string{"WALL"}, config.MaterialKindSolid)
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
	root := config.NewConfigRoot(cal, []*config.Sector{sec}, p, nil, geometry.XYZ{X: 1, Y: 1, Z: 1}, texH)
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
		t.Fatalf("expected 7 preset arms, got %d", got)
	}
	if vi.arm.cfg.Mode != CameraModeFirstPerson {
		t.Fatalf("expected initial arm to be first-person")
	}

	// Walk through every preset, step briefly to let spring lag converge, and confirm wraparound to first-person.
	sawTopDown := false
	sawFrontCam := false
	for step := 0; step < len(vi.arms); step++ {
		for f := 0; f < 60; f++ {
			en.Compute()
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
