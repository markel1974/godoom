package model

import (
	"fmt"
	"time"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/model/compilers"
	"github.com/markel1974/godoom/mr_tech/model/ithing"
	"github.com/markel1974/godoom/mr_tech/model/lights"
	"github.com/markel1974/godoom/mr_tech/model/materials"
	"github.com/markel1974/godoom/mr_tech/model/things"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
)

type ICompiler interface {
	Compile() ([]*volumes.Volume, []*lights.Light, error)
}

// Compiler represents a core game engine component for managing world, game objects, player interactions, and things.
type Compiler struct {
}

// NewCompiler initializes and returns a new instance of Compiler with default-nil-initialized fields.
func NewCompiler() *Compiler {
	return &Compiler{}
}

// Compile initializes and processes game data from the provided configuration, returning an error if compilation fails.
func (r *Compiler) Compile(cfg *config.Root) (*World, error) {
	now := time.Now()
	wd := NewWorld()
	fmt.Println("starting compiling world")
	gScale := cfg.ScaleFactor
	if gScale.X == 0 {
		gScale.X = 1
	}
	if gScale.Y == 0 {
		gScale.Y = 1
	}
	if gScale.Z == 0 {
		gScale.Z = 1
	}

	cfg.Scale(gScale)

	wd.SetScale(gScale)

	wd.SetLightmaps(cfg.Lightmaps)
	wd.SetEnvMaps(cfg.EnvMaps)

	mat := materials.NewMaterials(cfg.GetTextures())
	if err := mat.Setup(); err != nil {
		return nil, err
	}
	wd.SetMaterials(mat)

	pipeline := []ICompiler{
		compilers.NewCompiler2d(cfg, mat),
		compilers.NewCompiler3d(cfg, mat),
		compilers.NewCompilerLights(cfg.Lights),
	}

	allVolumes := volumes.NewVolumes(0)
	var allLights []*lights.Light

	for _, compiler := range pipeline {
		vs, ls, err := compiler.Compile()
		if err != nil {
			return nil, err
		}
		if len(vs) > 0 {
			allVolumes.Append(vs...)
		}
		if len(ls) > 0 {
			allLights = append(allLights, ls...)
		}
	}
	fmt.Printf("pipeline compiled in %s \n", time.Since(now))

	vols := NewVolumes(allVolumes)
	if err := vols.Setup(); err != nil {
		return nil, err
	}
	wd.SetVolumes(vols)
	fmt.Printf("volumes initialized in %s \n", time.Since(now))

	lh := NewLights(allLights)
	if err := lh.Setup(); err != nil {
		return nil, err
	}
	wd.SetLights(lh)
	fmt.Printf("lights initialized in %s \n", time.Since(now))

	th := NewThings(cfg.Calibration.MaxOverlaps, cfg.Calibration.SolverIterations, cfg.Things, vols, mat)
	if err := th.Setup(); err != nil {
		return nil, err
	}
	wd.SetThings(th)
	fmt.Printf("things initialized in %s \n", time.Since(now))

	pX, pY, pZ := cfg.Player.Position.X, cfg.Player.Position.Y, cfg.Player.Position.Z
	pLoc, _ := vols.QueryPoint(pX, pY, pZ)
	if pLoc == nil {
		return nil, fmt.Errorf("can't find 3d player location at X: %f Y: %f Z: %f\n", pX, pY, pZ)
	}
	player := things.NewPlayer(th, cfg.Player, pLoc, false)
	if err := player.Initialize(); err != nil {
		return nil, err
	}
	if k := th.GetThing(cfg.Player.DefaultWeaponId); k != nil {
		if weapon, ok := k.(*things.Weapon); ok {
			player.SetWeapon(weapon)
		}
	}
	th.SetPlayer(player)
	wd.SetPlayer(player)

	var ui []ithing.IThing
	for _, i := range cfg.UI {
		e := things.NewUI(th, i)
		th.AddStaticThing(e)
		ui = append(ui, e)
	}
	wd.SetUI(ui)

	cal := NewCalibration(cfg.Calibration, vols)
	if err := cal.Setup(); err != nil {
		return nil, err
	}
	wd.SetCalibration(cal)

	fmt.Printf("world compiled in %s (volumes: %d lights: %d)\n", time.Since(now), vols.Len(), lh.Len())
	return wd, nil
}
