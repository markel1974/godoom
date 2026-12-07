package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/engine"
	"github.com/markel1974/godoom/mr_tech/generators/common"
	"github.com/markel1974/godoom/mr_tech/generators/doom3"
	"github.com/markel1974/godoom/mr_tech/generators/duke3d"
	"github.com/markel1974/godoom/mr_tech/generators/dungeon"
	"github.com/markel1974/godoom/mr_tech/generators/jedi"
	"github.com/markel1974/godoom/mr_tech/generators/quake"
	"github.com/markel1974/godoom/mr_tech/generators/script"
	"github.com/markel1974/godoom/mr_tech/generators/wad"
	"github.com/markel1974/godoom/mr_tech/generators/wolfstein"
	"github.com/markel1974/godoom/mr_tech/model"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/api"
	"github.com/markel1974/godoom/mr_tech/version"
)

type ModeDef struct {
	Name    string
	Target  string
	Zip     bool
	Builder func(res common.IResources, target string, level int) (*config.Root, error)
}

func IntToBool(i int) bool {
	return i != 0
}

var _availableModes = []ModeDef{
	{
		Name:   "script",
		Target: "resources" + string(os.PathSeparator) + "dungeon" + string(os.PathSeparator) + "textures.zip",
		Zip:    true,
		Builder: func(res common.IResources, target string, level int) (*config.Root, error) {
			p := script.NewBuilder()
			return p.Build(res, script.StubOld2)
		},
	},
	{
		Name:   "dungeon",
		Target: "resources" + string(os.PathSeparator) + "dungeon" + string(os.PathSeparator) + "textures.zip",
		Zip:    true,
		Builder: func(res common.IResources, target string, level int) (*config.Root, error) {
			db := dungeon.NewBuilder()
			return db.Build(res, level)
		},
	},
	{
		Name:   "wolfstein",
		Target: "",
		Zip:    false,
		Builder: func(res common.IResources, target string, level int) (*config.Root, error) {
			p := wolfstein.NewBuilder()
			return p.Build(level)
		},
	},
	{
		Name: "doom",
		Zip:  false,
		//Target: "resources" + string(os.PathSeparator) + "wad" + string(os.PathSeparator) + "DOOM.WAD" + "||" + "resources" + string(os.PathSeparator) + "wad" + string(os.PathSeparator) + "NIGHT.WAD",
		Target: "resources" + string(os.PathSeparator) + "wad" + string(os.PathSeparator) + "DOOM.WAD",
		Builder: func(res common.IResources, target string, level int) (*config.Root, error) {
			wb := wad.NewBuilder()
			return wb.Build(res, target, level)
		},
	},
	{
		Name:   "jedi",
		Zip:    true,
		Target: "resources" + string(os.PathSeparator) + "jedi" + string(os.PathSeparator) + "jedi.zip",
		Builder: func(res common.IResources, target string, level int) (*config.Root, error) {
			jf := jedi.NewBuilder()
			return jf.Build(res, 0, target, level)
		},
	},
	{
		Name:   "outlaws",
		Zip:    true,
		Target: "resources" + string(os.PathSeparator) + "outlaws" + string(os.PathSeparator) + "outlaws2.zip",
		Builder: func(res common.IResources, target string, level int) (*config.Root, error) {
			jf := jedi.NewBuilder()
			return jf.Build(res, 1, target, level)
		},
	},
	{
		Name:   "quake",
		Zip:    false,
		Target: "resources" + string(os.PathSeparator) + "quake" + string(os.PathSeparator) + "pak0.pak",
		Builder: func(res common.IResources, target string, level int) (*config.Root, error) {
			qb := quake.NewBuilder()
			return qb.Setup(res, target, level)
		},
	},
	{
		Name:   "quake2",
		Zip:    false,
		Target: "resources" + string(os.PathSeparator) + "quake2" + string(os.PathSeparator) + "pak0.pak",
		Builder: func(res common.IResources, target string, level int) (*config.Root, error) {
			qb := quake.NewBuilder()
			return qb.Setup(res, target, level)
		},
	},
	{
		Name:   "quake3",
		Zip:    false,
		Target: "resources" + string(os.PathSeparator) + "quake3arena" + string(os.PathSeparator) + "pak0.pk3",
		Builder: func(res common.IResources, target string, level int) (*config.Root, error) {
			qb := quake.NewBuilder()
			return qb.Setup(res, target, level)
		},
	},
	{
		Name:   "doom3",
		Zip:    false,
		Target: "resources" + string(os.PathSeparator) + "doom3" + string(os.PathSeparator) + "pak000.pk4",
		Builder: func(res common.IResources, target string, level int) (*config.Root, error) {
			qb := doom3.NewBuilder()
			return qb.Setup(res, target, level)
		},
	},
	{
		Name:   "duke3d",
		Zip:    false,
		Target: "resources" + string(os.PathSeparator) + "duke3d" + string(os.PathSeparator) + "DUKE3D.GRP",
		Builder: func(res common.IResources, target string, level int) (*config.Root, error) {
			b := duke3d.NewBuilder()
			return b.Build(res, target, level)
		},
	},
}

func main() {
	var showHelp bool
	var showVersion bool
	var mode int
	var level int
	var width int
	var height int
	var fps int
	var enableShadows int
	var enableShadowLights int
	var enableSunCSM int
	var enableHorizonFog int
	var msaaSamples int
	var renderScale float64
	var enableVSync int
	var enableFXAA int
	var enableBloom int

	var helpModes strings.Builder
	for idx, v := range _availableModes {
		helpModes.WriteString(fmt.Sprintf("[%d = %s]", idx, v.Name))
	}

	flag.BoolVar(&showHelp, "h", false, "show this help")
	flag.BoolVar(&showVersion, "v", false, "show version")
	flag.IntVar(&mode, "m", 2, helpModes.String())
	flag.IntVar(&level, "l", 1, "level number")
	flag.IntVar(&fps, "fps", 60, "fps")
	flag.IntVar(&width, "width", 640, "width")
	flag.IntVar(&height, "height", 480, "height")
	flag.IntVar(&enableShadows, "shadows", 1, "enable shadows")
	flag.IntVar(&enableShadowLights, "shadowLights", 1, "enable shadows lights")
	flag.IntVar(&enableSunCSM, "sun", -1, "enable outdoor directional sun and CSM shadows [-1 = config, 0 = off, 1 = on]")
	flag.IntVar(&enableHorizonFog, "fog", -1, "enable atmospheric horizon fog [-1 = config, 0 = off, 1 = on]")
	flag.IntVar(&msaaSamples, "msaa", model.DefaultMSAASamples, "MSAA samples for the 3D scene [0 = off, 2, 4, 8]")
	flag.Float64Var(&renderScale, "scale", 1.0, "internal 3D render resolution scale (e.g. 0.5, 0.75, 1.0)")
	flag.IntVar(&enableVSync, "vsync", 1, "enable vsync [0 = off, 1 = on]")
	flag.IntVar(&enableFXAA, "fxaa", 1, "enable FXAA post-process antialiasing [0 = off, 1 = on]")
	flag.IntVar(&enableBloom, "bloom", 1, "enable Bloom [0 = off, 1 = on]")
	flag.Parse()

	if showHelp {
		flag.Usage()
		return
	}

	if showVersion {
		fmt.Println(version.AppName, version.AppVersion)
		return
	}

	if mode < 0 || mode >= len(_availableModes) {
		fmt.Println("Invalid mode")
		return
	}

	if !model.IsValidMSAASamples(msaaSamples) {
		fmt.Println("Invalid msaa value (allowed: 0, 2, 4, 8)")
		return
	}

	if renderScale <= 0 || renderScale > 2.0 {
		fmt.Println("Invalid scale value (allowed: (0, 2.0])")
		return
	}

	gen := _availableModes[mode]

	app := NewApp()
	if err := app.Setup(gen.Zip, gen.Target, width, height, fps); err != nil {
		fmt.Println("Error setting up application:", err)
		return
	}

	// Align the physics and animation time bases with the engine's fixed
	// timestep (NOT the render frame rate): rigid_body entity dt and the
	// textures tick ratio must follow the simulation clock so the world
	// advances at a deterministic rate regardless of -fps.
	engine.AlignSimulationTimebases()

	cfg, err := buildLevelConfig(app, gen, level)
	if err != nil {
		fmt.Println(err)
		return
	}
	runtime.GC()

	en := engine.NewEngine()
	ctx, err := compileAndPrepareEngine(app, en, cfg, enableShadows, enableShadowLights, enableBloom, enableSunCSM, enableHorizonFog, msaaSamples, renderScale, enableFXAA, enableVSync)
	if err != nil {
		fmt.Println(err)
		return
	}
	cfg = nil
	runtime.GC()

	render := open_gl.NewRender(ctx)
	if err = render.Setup(en); err != nil {
		fmt.Println(err)
		return
	}
	render.Start()
	app.WaitExit()
}

// buildLevelConfig runs the selected level generator and immediately releases the raw asset container.
func buildLevelConfig(app *App, gen ModeDef, level int) (*config.Root, error) {
	res := app.GetResources()
	target := app.GetPath()
	cfg, err := gen.Builder(res, target, level)
	res = nil
	_ = app.ReleaseResources()
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

// compileAndPrepareEngine compiles the engine configuration, applies calibration flags, and creates the window context.
func compileAndPrepareEngine(app *App, en *engine.Engine, cfg *config.Root, enableShadows, enableShadowLights, enableBloom, enableSunCSM, enableHorizonFog, msaaSamples int, renderScale float64, enableFXAA, enableVSync int) (api.IContext, error) {
	if err := en.Setup(cfg); err != nil {
		return nil, err
	}
	cal := en.GetCalibration()
	cal.EnableShadows = IntToBool(enableShadows)
	cal.EnableShadowLights = IntToBool(enableShadowLights)
	if enableSunCSM >= 0 {
		cal.EnableSunCSM = IntToBool(enableSunCSM)
	}
	if enableHorizonFog >= 0 {
		cal.EnableHorizonFog = IntToBool(enableHorizonFog)
	}
	cal.MSAASamples = msaaSamples
	cal.RenderScale = renderScale
	cal.EnableFXAA = IntToBool(enableFXAA)
	cal.EnableBloom = IntToBool(enableBloom)
	return app.GetContext(cfg.Player, IntToBool(enableVSync)), nil
}
