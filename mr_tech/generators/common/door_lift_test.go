package common

import (
	"math"
	"testing"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model"
	"github.com/markel1974/godoom/mr_tech/model/materials"
	"github.com/markel1974/godoom/mr_tech/model/things"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
	"github.com/markel1974/godoom/mr_tech/textures"
)

type liftTestTexHandler struct{ tex *textures.Texture }

func (s *liftTestTexHandler) GetNames() []string { return []string{"SOLID"} }
func (s *liftTestTexHandler) GetFrames(_ []string) []*textures.Texture {
	return []*textures.Texture{s.tex}
}

func buildLiftTestBox(mat *config.Material, hw, hd, hh float64) *config.Model3DEntry {
	p := [8]geometry.XYZ{
		{X: -hw, Y: -hd, Z: -hh},
		{X: hw, Y: -hd, Z: -hh},
		{X: hw, Y: hd, Z: -hh},
		{X: -hw, Y: hd, Z: -hh},
		{X: -hw, Y: -hd, Z: hh},
		{X: hw, Y: -hd, Z: hh},
		{X: hw, Y: hd, Z: hh},
		{X: -hw, Y: hd, Z: hh},
	}
	quad := func(a, b, c, d int) [2]config.Model3DEntryTriangle {
		t1 := config.NewModel3DEntryTriangle(mat)
		t1.Vertices[0] = config.Model3DEntryVertex{Pos: p[a], U: 0, V: 0}
		t1.Vertices[1] = config.Model3DEntryVertex{Pos: p[b], U: 1, V: 0}
		t1.Vertices[2] = config.Model3DEntryVertex{Pos: p[c], U: 1, V: 1}
		t2 := config.NewModel3DEntryTriangle(mat)
		t2.Vertices[0] = config.Model3DEntryVertex{Pos: p[a], U: 0, V: 0}
		t2.Vertices[1] = config.Model3DEntryVertex{Pos: p[c], U: 1, V: 1}
		t2.Vertices[2] = config.Model3DEntryVertex{Pos: p[d], U: 0, V: 1}
		return [2]config.Model3DEntryTriangle{t1, t2}
	}
	var tris []config.Model3DEntryTriangle
	for _, q := range [][4]int{
		{0, 1, 5, 4},
		{1, 2, 6, 5},
		{2, 3, 7, 6},
		{3, 0, 4, 7},
		{4, 5, 6, 7},
		{3, 2, 1, 0},
	} {
		pair := quad(q[0], q[1], q[2], q[3])
		tris = append(tris, pair[0], pair[1])
	}
	m := config.NewModel3DEntry(1, []string{"default"}, []string{"death", "die"})
	m.Frames[0] = config.NewModel3DEntryFrame(tris)
	return m
}

func makeLiftTestWorld(t *testing.T, lip float64, openZ float64, waitSeconds float64, activation config.DoorActivation, extra []*config.Thing, playerX float64) (*model.Things, *things.Player, *things.Door) {
	t.Helper()
	matTex := textures.NewTexture("SOLID", 1, 64, 64, false)
	cfgMat := config.NewConfigMaterial("solid", []string{"SOLID"}, config.MaterialKindSolid)
	mats := materials.NewMaterials(&liftTestTexHandler{tex: matTex})
	tMat := mats.GetMaterial(cfgMat)

	vol := volumes.NewVolumeConcrete(0, "floor", "floor", aabb.NewTree(512, 0.0), collisions.NewSolver(false, 10, 0.1, 0.5, 0, 0, 9.8), false)
	vol.AddFace(volumes.NewFace([3]geometry.XYZ{{X: -500, Y: -500, Z: 0}, {X: 500, Y: -500, Z: 0}, {X: 500, Y: 500, Z: 0}}, tMat))
	vol.AddFace(volumes.NewFace([3]geometry.XYZ{{X: -500, Y: -500, Z: 0}, {X: 500, Y: 500, Z: 0}, {X: -500, Y: 500, Z: 0}}, tMat))
	vols := model.NewVolumesFromSlice([]*volumes.Volume{vol})
	if err := vols.Setup(); err != nil {
		t.Fatalf("volumes setup: %v", err)
	}

	const halfH = 32.0
	plat := NewDoor("plat", geometry.XYZ{X: 0, Y: 0, Z: lip - halfH}, 0, 1000.0, 0, &config.DoorSpec{
		OpenOffset:  geometry.XYZ{Z: openZ},
		Speed:       120.0,
		WaitSeconds: waitSeconds,
		Activation:  activation,
	})
	plat.Thing.Radius = 64
	plat.Thing.Height = 64
	plat.Thing.GForce = 0
	plat.Thing.Element3D = buildLiftTestBox(cfgMat, 64, 64, halfH)
	cfgs := []*config.Thing{plat.Thing}
	for _, ex := range extra {
		if ex.Element3D == nil {
			ex.Element3D = buildLiftTestBox(cfgMat, ex.Radius, ex.Radius, ex.Height*0.5)
		}
		cfgs = append(cfgs, ex)
	}

	th := model.NewThings(64, 10, cfgs, vols, mats)
	if err := th.Setup(); err != nil {
		t.Fatalf("things setup: %v", err)
	}

	pCfg := config.NewConfigPlayer(geometry.XYZ{X: playerX, Y: 0, Z: 23}, 0, 50, 200, 20, 46)
	_ = NewPlayer(pCfg)
	pCfg.GForce = 9.8 * 50
	pCfg.MaxStepFactor = 0.5
	player := things.NewPlayer(th, pCfg, vol, false)
	if err := player.Initialize(); err != nil {
		t.Fatalf("player init: %v", err)
	}
	player.GetEntity().MoveCenterTo(playerX, 0, 23)
	th.SetPlayer(player)

	return th, player, th.GetThing("plat").(*things.Door)
}

func TestDownwardLiftLowersWaitsRisesWithRiderAndReleases(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	// Start with top=64 and lower by OpenOffset.Z=-64 down to floor Z=0.
	th, pl, plat := makeLiftTestWorld(t, 64.0, -64.0, 0.25, config.DoorActivateTouch, nil, -95.0)

	// Walk into the side of the lift to trigger lowering, then step onto it and ride up.
	reachedBottom := false
	roseBackToTop := false
	for tick := 0; tick < 160; tick++ {
		px, _, _ := pl.GetEntity().GetCenter()
		if px < -10 {
			pl.GetEntity().SetVx(100)
		} else {
			pl.GetEntity().SetVx(0)
		}
		th.StagePrepare()
		th.StageAdd(pl)
		th.StageAdd(plat) // Doors are ordinary IThings and are staged like any other thing.
		cpx, cpy, cpz := pl.GetEntity().GetCenter()
		th.Compute(cpx, cpy, cpz)

		_, _, pz := plat.GetEntity().GetCenter()
		topZ := pz + 32.0
		if topZ <= 0.1 {
			reachedBottom = true
		}
		if reachedBottom && topZ >= 63.9 {
			roseBackToTop = true
		}
	}
	if !reachedBottom {
		t.Fatalf("expected downward lift to lower to bottom Z=0")
	}
	if !roseBackToTop {
		t.Fatalf("expected downward lift to rise back to top Z=64 even while player stands on it")
	}

	_, _, finalTop := plat.GetEntity().GetCenter()
	finalTop += 32.0
	_, _, plZ := pl.GetEntity().GetCenter()
	if math.Abs(finalTop-64.0) > 0.2 {
		t.Fatalf("expected lift to stay cleanly at top 64.0 after arrival without immediately dropping, got %.2f", finalTop)
	}
	if math.Abs((plZ-23.0)-64.0) > 0.2 || pl.GetEntity().GetVz() > 1.0 {
		t.Fatalf("expected rider settled at top Z=64.0 with vz=0, got bot=%.2f vz=%.2f", plZ-23.0, pl.GetEntity().GetVz())
	}

	// Step off the lift so touch releases, then walk back onto it to confirm re-triggering.
	pl.GetEntity().MoveCenterTo(-150, 0, 23)
	for tick := 0; tick < 35; tick++ {
		th.StagePrepare()
		th.StageAdd(pl)
		th.StageAdd(plat)
		cpx, cpy, cpz := pl.GetEntity().GetCenter()
		th.Compute(cpx, cpy, cpz)
	}
	pl.GetEntity().MoveCenterTo(0, 0, 87)
	retriggered := false
	for tick := 0; tick < 20; tick++ {
		th.StagePrepare()
		th.StageAdd(pl)
		th.StageAdd(plat)
		cpx, cpy, cpz := pl.GetEntity().GetCenter()
		th.Compute(cpx, cpy, cpz)
		_, _, pz := plat.GetEntity().GetCenter()
		if pz+32.0 < 63.0 {
			retriggered = true
			break
		}
	}
	if !retriggered {
		t.Fatalf("expected downward lift to re-trigger cleanly once rider walked off and returned")
	}
}

func TestRisingPlatformStepUpSettlingAndStageCommit(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	// Lip=16 (stepable) touch-activated rising platform where plat ID < player ID and StageCommit stages it.
	crate := config.NewConfigThing("crate", geometry.XYZ{X: 20, Y: 0, Z: 28}, 0, config.ThingThrowableDef, 20, 12, 24, 0)
	crate.GForce = 9.8 * 50
	crate.OnBind = func(config.IThingConfig) {}
	crate.OnThinking = func(float64, float64, float64) {}
	crate.OnCollision = func(config.IThingConfig, float64) {}
	crate.OnImpact = func(config.IThingConfig, string, float64, float64, float64, float64, float64) {}

	th, pl, plat := makeLiftTestWorld(t, 16.0, 64.0, 2.0, config.DoorActivateTouch, []*config.Thing{crate}, -90.0)
	crateThing := th.GetThing("crate")
	crateThing.GetEntity().SetRotationEuler(0, 0, 0)
	crateThing.GetEntity().MoveCenterTo(20, 0, 28)

	maxSep := 0.0
	for tick := 0; tick < 55; tick++ {
		if px, _, _ := pl.GetEntity().GetCenter(); px < -20 {
			pl.GetEntity().SetVx(120)
		} else {
			pl.GetEntity().SetVx(0)
		}
		crateThing.WakeUp()
		th.StagePrepare()
		th.StageAdd(pl)
		th.StageAdd(crateThing)
		th.StageAdd(plat) // Doors are ordinary IThings and are staged like any other thing.
		cpx, cpy, cpz := pl.GetEntity().GetCenter()
		th.Compute(cpx, cpy, cpz)

		_, _, dz := plat.GetEntity().GetCenter()
		_, _, pzp := pl.GetEntity().GetCenter()
		if sep := (pzp - 23.0) - (dz + 32.0); tick > 10 && sep > maxSep {
			maxSep = sep
		}
	}

	_, _, dz := plat.GetEntity().GetCenter()
	px, _, pz := pl.GetEntity().GetCenter()
	_, _, cz := crateThing.GetEntity().GetCenter()
	topZ := dz + 32.0
	if math.Abs(topZ-80.0) > 0.2 {
		t.Fatalf("expected rising platform to reach Z=80.0, got %.2f", topZ)
	}
	if px <= -64.0 || math.Abs((pz-23.0)-80.0) > 0.2 || !pl.GetEntity().IsOnGround() {
		t.Fatalf("expected player to step onto rising platform and reach top=80.0 grounded, got x=%.2f bot=%.2f og=%v", px, pz-23.0, pl.GetEntity().IsOnGround())
	}
	if maxSep > 0.25 {
		t.Fatalf("expected zero-launch arrival without catapulting rider above platform, got maxSep=%.3f", maxSep)
	}
	crateBot := cz - crateThing.GetEntity().ProjectExtent(0, 0, 1)
	if math.Abs(crateBot-80.0) > 0.25 || crateThing.GetEntity().GetVz() > 1.0 {
		t.Fatalf("expected 6-DoF crate to settle on top at Z=80.0 without launch, got bot=%.2f vz=%.2f", crateBot, crateThing.GetEntity().GetVz())
	}
}
