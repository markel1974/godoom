package metrics

import (
	"math"
	"testing"
	"unsafe"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/engine"
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/textures"
)

type flashlightTexStub struct {
	tex *textures.Texture
}

func (s *flashlightTexStub) GetNames() []string { return []string{"WALL"} }
func (s *flashlightTexStub) GetFrames([]string) []*textures.Texture {
	return []*textures.Texture{s.tex}
}

func newFlashlightTestEngine(t *testing.T) *engine.Engine {
	t.Helper()
	wallTex := textures.NewTexture("WALL", 1, 4, 4, false)
	texH := &flashlightTexStub{tex: wallTex}
	cal := config.NewConfigCalibration()
	mat := config.NewConfigMaterial("m", []string{"WALL"}, config.MaterialKindSolid)
	sec := config.NewConfigSector("0", 1.0, config.LightKindAmbient, 100)
	sec.FloorY = 0
	sec.CeilY = 256
	sec.Floor = mat
	sec.Ceil = mat
	sec.Segments = []*config.Segment{
		func() *config.Segment {
			s := config.NewConfigSegment("0", config.SegmentWall, geometry.XY{X: -600, Y: -600}, geometry.XY{X: 600, Y: -600})
			s.Middle = mat
			return s
		}(),
		func() *config.Segment {
			s := config.NewConfigSegment("0", config.SegmentWall, geometry.XY{X: 600, Y: -600}, geometry.XY{X: 600, Y: 600})
			s.Middle = mat
			return s
		}(),
		func() *config.Segment {
			s := config.NewConfigSegment("0", config.SegmentWall, geometry.XY{X: 600, Y: 600}, geometry.XY{X: -600, Y: 600})
			s.Middle = mat
			return s
		}(),
		func() *config.Segment {
			s := config.NewConfigSegment("0", config.SegmentWall, geometry.XY{X: -600, Y: 600}, geometry.XY{X: -600, Y: -600})
			s.Middle = mat
			return s
		}(),
	}
	plCfg := config.NewConfigPlayer(geometry.XYZ{X: 12, Y: -18, Z: 40}, 0.0, 40, 1800, 2.5, 66.0)
	plCfg.OnBind = func(config.IThingConfig) {}
	root := config.NewConfigRoot(cal, []*config.Sector{sec}, plCfg, nil, geometry.XYZ{X: 1, Y: 1, Z: 1}, texH)
	en := engine.NewEngine()
	if err := en.Setup(root); err != nil {
		t.Fatalf("engine setup failed: %v", err)
	}
	return en
}

func readMat16(ptr *float32) [16]float32 {
	return *(*[16]float32)(unsafe.Pointer(ptr))
}

func TestFlashlightStaysAttachedToPlayerHandAcrossAllCameraArms(t *testing.T) {
	en := newFlashlightTestEngine(t)
	vi := en.GetViewMatrix()
	pl := en.GetPlayer()
	pl.SetPitchOptions(-1.5, 1.5, 0.01)
	pl.AddAngle(0.45)
	pl.SetPitch(-20.0)

	camMetrics := NewMap()
	handMetrics := NewMap()
	camMetrics.SetOrthoSize(4096, 1.0, 4000.0)
	handMetrics.SetOrthoSize(4096, 1.0, 4000.0)
	scaleX, scaleY := camMetrics.GetScale3d(1280, 720, 16.0/9.0, 75.0)

	fl := NewFlashlight(pl.GetFlash())
	fl.Rebuild(1280, 720)

	const (
		posOffX  = float32(7.5)
		posOffY  = float32(-3.25)
		aimOffX  = float32(11.0)
		aimOffY  = float32(-2.0)
		swaySens = float32(0.5)
	)

	// Step 0: First-person baseline (matches RenderAdvance + RenderStart post-sync ViewMatrix).
	en.Compute()
	vi.Update(pl)
	camMetrics.Update(vi, scaleX, scaleY)
	handMetrics.UpdateFromPlayer(pl, scaleX, scaleY)
	fl.UpdateWithHand(camMetrics, handMetrics, posOffX, posOffY, aimOffX, aimOffY, swaySens)

	baseShadow := readMat16(fl.GetShadowSpacePtr())
	baseWorldOriginX, baseWorldOriginY, baseWorldOriginZ := handMetrics.TransformPointToWorld(posOffX, posOffY, 0.0)
	aimLocalX, aimLocalY, aimLocalZ := fl.computeAim(aimOffX, aimOffY, swaySens)
	baseWorldTargetX, baseWorldTargetY, baseWorldTargetZ := handMetrics.TransformPointToWorld(
		aimLocalX*flashAimDistance,
		aimLocalY*flashAimDistance,
		aimLocalZ*flashAimDistance,
	)
	baseDirWorldX, baseDirWorldY, baseDirWorldZ := normalize(
		baseWorldTargetX-baseWorldOriginX,
		baseWorldTargetY-baseWorldOriginY,
		baseWorldTargetZ-baseWorldOriginZ,
	)

	sawElevatedCam := false
	sawReverseFrontCam := false

	// Walk all 7 classic camera presets (FirstPerson, OverShoulder, ThirdPerson, WideChase, CinematicLow, TopDown, FrontCam).
	for step := 0; step < 7; step++ {
		for f := 0; f < 40; f++ {
			en.Compute()
			vi.Update(pl)
		}
		camMetrics.Update(vi, scaleX, scaleY)
		handMetrics.UpdateFromPlayer(pl, scaleX, scaleY)
		fl.UpdateWithHand(camMetrics, handMetrics, posOffX, posOffY, aimOffX, aimOffY, swaySens)

		// 1. Shadow frustum matrix must stay anchored to player's hand identically across every camera arm.
		gotShadow := readMat16(fl.GetShadowSpacePtr())
		for i := range 16 {
			if math.Abs(float64(gotShadow[i]-baseShadow[i])) > 1e-4 {
				t.Fatalf("arm step %d mutated shadowSpace[%d]: got %v, want %v", step, i, gotShadow[i], baseShadow[i])
			}
		}

		// 2. Active-camera origin and aim from Resolve must map back to the exact same world hand ray.
		ox, oy, oz, ax, ay, az := fl.Resolve(posOffX, posOffY, swaySens)
		wx, wy, wz := camMetrics.TransformPointToWorld(ox, oy, oz)
		if math.Abs(float64(wx-baseWorldOriginX)) > 1e-2 ||
			math.Abs(float64(wy-baseWorldOriginY)) > 1e-2 ||
			math.Abs(float64(wz-baseWorldOriginZ)) > 1e-2 {
			t.Fatalf("arm step %d world origin drifted: got (%v,%v,%v), want (%v,%v,%v)",
				step, wx, wy, wz, baseWorldOriginX, baseWorldOriginY, baseWorldOriginZ)
		}

		// 3. Replicating shader math normalize((u_flashDir * 512.0) - u_flashPosView) must point along player's hand ray.
		txW, tyW, tzW := camMetrics.TransformPointToWorld(ax*flashAimDistance, ay*flashAimDistance, az*flashAimDistance)
		dxW, dyW, dzW := normalize(txW-wx, tyW-wy, tzW-wz)
		if math.Abs(float64(dxW-baseDirWorldX)) > 1e-3 ||
			math.Abs(float64(dyW-baseDirWorldY)) > 1e-3 ||
			math.Abs(float64(dzW-baseDirWorldZ)) > 1e-3 {
			t.Fatalf("arm step %d world dir drifted: got (%v,%v,%v), want (%v,%v,%v)",
				step, dxW, dyW, dzW, baseDirWorldX, baseDirWorldY, baseDirWorldZ)
		}

		// 4. Mid-range target point on player hand ray must project straight to center (0.5, 0.5) of shadow map.
		testX := baseWorldOriginX + baseDirWorldX*120.0
		testY := baseWorldOriginY + baseDirWorldY*120.0
		testZ := baseWorldOriginZ + baseDirWorldZ*120.0
		cx, cy, _, cw := transformPoint4x4(gotShadow, testX, testY, testZ)
		if cw <= 0 {
			t.Fatalf("arm step %d shadow target fell behind shadow frustum: w=%v", step, cw)
		}
		uvX := (cx/cw)*0.5 + 0.5
		uvY := (cy/cw)*0.5 + 0.5
		if math.Abs(float64(uvX-0.5)) > 1e-3 || math.Abs(float64(uvY-0.5)) > 1e-3 {
			t.Fatalf("arm step %d shadow center misaligned: uv=(%.4f, %.4f)", step, uvX, uvY)
		}

		if step > 0 && math.Abs(float64(oz)) > 5.0 {
			sawElevatedCam = true
		}
		// In FrontCam, view-space spotlight vector points toward the camera (+Z_view).
		svz := az*flashAimDistance - oz
		if svz > 0 {
			sawReverseFrontCam = true
		}

		vi.ToggleArm()
	}

	if !sawElevatedCam {
		t.Fatalf("expected non-zero ResolveOrigin Z offset in orbiting camera presets")
	}
	if !sawReverseFrontCam {
		t.Fatalf("expected FrontCam to flip spotlight direction toward viewer (+Z view) while anchored to player hand")
	}
}

func TestUpdateWithAimSameFrameAndZeroAllocs(t *testing.T) {
	en := newFlashlightTestEngine(t)
	vi := en.GetViewMatrix()
	pl := en.GetPlayer()
	en.Compute()
	vi.Update(pl)

	camMetrics := NewMap()
	handMetrics := NewMap()
	camMetrics.SetOrthoSize(4096, 1.0, 4000.0)
	handMetrics.SetOrthoSize(4096, 1.0, 4000.0)
	scaleX, scaleY := camMetrics.GetScale3d(1280, 720, 16.0/9.0, 75.0)
	camMetrics.Update(vi, scaleX, scaleY)
	handMetrics.UpdateFromPlayer(pl, scaleX, scaleY)

	flFresh := NewFlashlight(pl.GetFlash())
	flFresh.Rebuild(1280, 720)
	flHand := NewFlashlight(pl.GetFlash())
	flHand.Rebuild(1280, 720)

	// Legacy fallback before UpdateWithHand uses passed offset at z=0 and computeAim.
	wantAimX, wantAimY, wantAimZ := flFresh.computeAim(5.0, -2.0, 0.5)
	oxF, oyF, ozF, axF, ayF, azF := flFresh.Resolve(5.0, -2.0, 0.5)
	if oxF != 5.0 || oyF != -2.0 || ozF != 0 || axF != wantAimX || ayF != wantAimY || azF != wantAimZ {
		t.Fatalf("fallback Resolve mismatch: got (%v,%v,%v,%v,%v,%v)", oxF, oyF, ozF, axF, ayF, azF)
	}

	// When camera == hand (first-person), UpdateWithHand keeps exact origin and z=0 without round-trip drift.
	flHand.UpdateWithHand(camMetrics, camMetrics, 5.0, -2.0, 8.0, -3.0, 0.5)
	oxH, oyH, ozH, axH, ayH, azH := flHand.Resolve(5.0, -2.0, 0.5)
	wantHandX, wantHandY, wantHandZ := flHand.computeAim(8.0, -3.0, 0.5)
	if oxH != 5.0 || oyH != -2.0 || ozH != 0 || axH != wantHandX || ayH != wantHandY || azH != wantHandZ {
		t.Fatalf("first-person Resolve mismatch: got (%v,%v,%v,%v,%v,%v)", oxH, oyH, ozH, axH, ayH, azH)
	}

	// Verify UpdateWithHand and UpdateFromPlayer do not allocate per frame.
	vi.ToggleArm()
	en.Compute()
	vi.Update(pl)
	camMetrics.Update(vi, scaleX, scaleY)
	allocs := testing.AllocsPerRun(100, func() {
		handMetrics.UpdateFromPlayer(pl, scaleX, scaleY)
		flHand.UpdateWithHand(camMetrics, handMetrics, 5.0, -2.0, 8.0, -3.0, 0.5)
	})
	if allocs > 0 {
		t.Fatalf("expected 0 allocations per frame, got %.1f", allocs)
	}
}
