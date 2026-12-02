package q3

import (
	"fmt"
	_ "image/jpeg"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/generators/common"
	"github.com/markel1974/godoom/mr_tech/generators/quake/interfaces"
	"github.com/markel1974/godoom/mr_tech/generators/quake/lumps"
	common2 "github.com/markel1974/godoom/mr_tech/generators/quake/textures"
	"github.com/markel1974/godoom/mr_tech/geometry"
)

// BSPVersionQ3 represents the BSP version number used for Quake 3 map files.
const BSPVersionQ3 int = 46

const GForce = 9.8 * 50

const JumpForce = GForce * 8

// BSPReader provides functionality to parse and read Quake 3 BSP (Binary Space Partitioning) map files.
type BSPReader struct {
	arc         interfaces.IArchive
	headers     lumps.Headers3
	rs          io.ReadSeeker
	texManager  *common2.Textures
	playerAngle float64
	playerPos   geometry.XYZ
	shaders     *Shaders
}

// NewQ3BSPReader creates a new instance of BSPReader with the provided archive and ReadSeeker.
func NewQ3BSPReader(arc interfaces.IArchive, rs io.ReadSeeker) *BSPReader {
	q3 := &BSPReader{
		arc:        arc,
		rs:         rs,
		texManager: common2.NewTextures(),
		shaders:    NewShaders(),
	}

	return q3
}

// Setup initializes the BSPReader by parsing the header, validating file format, and loading shaders for additive materials.
func (q3 *BSPReader) Setup() error {
	_, err := q3.rs.Seek(0, io.SeekStart)
	if err != nil {
		return err
	}
	q3.headers, err = lumps.NewHeader3(q3.rs)
	if string(q3.headers.Magic[:]) != "IBSP" || q3.headers.Version != 46 {
		return fmt.Errorf("formato Quake 3 non valido (Magic: %s, Versione: %d)", string(q3.headers.Magic[:]), q3.headers.Version)
	}
	q3.shaders = NewShaders()
	if err = q3.shaders.Parse(q3.arc); err != nil {
		return err
	}
	return nil
}

// GetArchive returns the IArchive instance associated with the BSPReader.
func (q3 *BSPReader) GetArchive() interfaces.IArchive {
	return q3.arc
}

// GetPlayerInfo retrieves the player's view angle (in radians) and position in 3D space.
func (q3 *BSPReader) GetPlayerInfo() (float64, geometry.XYZ) {
	return q3.playerAngle, q3.playerPos
}

// GetTextures retrieves the texture manager containing the loaded textures for the current Q3 BSP file.
func (q3 *BSPReader) GetTextures() *common2.Textures {
	return q3.texManager
}

// GetHeaders retrieves the header structure (lumps.Headers3) of the Quake 3 BSP file contained in the BSPReader.
func (q3 *BSPReader) GetHeaders() lumps.Headers3 {
	return q3.headers
}

func (q3 *BSPReader) GetRawFaces(modelIdx int) ([]*lumps.RawFace3, error) {
	noDraws := q3.shaders.NoDraws()
	rawFaces, err := lumps.NewRawFaces3(q3.rs, q3.headers, modelIdx, noDraws)
	if err != nil {
		return nil, err
	}
	q3.compileTextures(rawFaces)
	return rawFaces, nil
}

// compileTextures loads and registers unique textures from a list of faces, supporting JPEG and TGA formats.
func (q3 *BSPReader) compileTextures(faces []*lumps.RawFace3) {
	// Map to track if a physical texture NEEDS alpha test.
	// If it doesn't need alpha test, we can force it to be opaque.
	needsAlphaTest := make(map[string]bool)

	for _, f := range faces {
		texNameLC := f.TexName
		hasAlpha := q3.shaders.HasAlphaTest(texNameLC)

		if animMap := q3.shaders.GetAnimMap(texNameLC); len(animMap) > 0 {
			for _, frameTex := range animMap {
				frameLC := strings.ToLower(frameTex)
				if existing, ok := needsAlphaTest[frameLC]; !ok || (!existing && hasAlpha) {
					needsAlphaTest[frameLC] = hasAlpha
				}
			}
		} else {
			targetTex := texNameLC
			if diffMap := q3.shaders.GetDiffuseMap(texNameLC); len(diffMap) > 0 {
				targetTex = strings.ToLower(diffMap)
			}
			if existing, ok := needsAlphaTest[targetTex]; !ok || (!existing && hasAlpha) {
				needsAlphaTest[targetTex] = hasAlpha
			}
		}
	}

	il := NewImageLoader(q3.arc, q3.texManager, q3.shaders)
	for texName, requiresAlpha := range needsAlphaTest {
		forceOpaque := !requiresAlpha
		if err := il.Load(texName, forceOpaque); err != nil {
			fmt.Printf("Warning: %s\n", err.Error())
			continue
		}
	}
}

// GetExternalBModelFileName retrieves the external BSP model filename associated with the given classname.
func (q3 *BSPReader) GetExternalBModelFileName(classname string) string {
	return _q3DictBModel[classname]
}

// GetModelFileName retrieves the file path of the model associated with the given classname from the model filename map.
func (q3 *BSPReader) GetModelFileName(classname string) string {
	return _q3DictModelFilename[classname]
}

// Build processes entities and geometry from a BSPReader, organizing them into the root config structure.
func (q3 *BSPReader) Build(root *config.Root) error {
	const volumesCount = float64(128)
	mIdx := 0
	rawFaces, rfErr := q3.GetRawFaces(mIdx)
	if rfErr != nil {
		return rfErr
	}
	entities, eErr := lumps.NewEntities3(q3.rs, q3.headers)
	if eErr != nil {
		return eErr
	}
	things := NewThings(q3.arc, q3.shaders, q3.texManager)
	lights := NewLights(entities)
	volumes := NewVolumes(q3.shaders, volumesCount)

	type playerData struct {
		name     string
		path     string
		isPlayer bool
	}

	playersIdx := 0
	var playersBot []playerData
	const playersPath = "models/players/"
	if ps, _ := q3.arc.ReadDir(playersPath); len(ps) > 0 {
		for _, name := range ps {
			playersBot = append(playersBot, playerData{
				name:     name,
				path:     playersPath + name + "/",
				isPlayer: true,
			})
		}
	}

	playerSpawned := false
	teleport := NewTeleport()
	teleport.Collect(entities)
	for _, ent := range entities {
		classname := ent.Properties["classname"]
		baseClass := classname
		if z := strings.Split(classname, "_"); len(z) > 1 {
			baseClass, _ = z[0], z[1]
		}
		var pos geometry.XYZ
		if origin, ok := ent.GetProperty("origin"); ok {
			x, y, z, _ := lumps.ParseVector(origin)
			pos = lumps.CreateXYZ(x, y, z)
		}

		if modelProp := ent.Properties["model"]; strings.HasPrefix(modelProp, "*") {
			modelIdx, _ := strconv.Atoi(modelProp[1:])
			if strings.HasPrefix(classname, "func_door") || strings.HasPrefix(classname, "func_plat") || strings.HasPrefix(classname, "func_train") || strings.HasPrefix(classname, "func_button") {
				rawFaces, err := q3.GetRawFaces(modelIdx)
				if err != nil {
					fmt.Printf("warning on internal bmodel %s (index %d): %v\n", classname, modelIdx, err)
					continue
				}
				cThing, err := things.CreateInternalBModel(rawFaces, pos, ent)
				if err != nil {
					fmt.Printf("warning on internal bmodel %s (index %d): %v\n", classname, modelIdx, err)
					continue
				}
				root.Things = append(root.Things, cThing)
			} else if classname == "trigger_teleport" {
				rawFaces, err := q3.GetRawFaces(modelIdx)
				if err != nil {
					continue
				}
				var pts []geometry.XYZ
				for _, rf := range rawFaces {
					pts = append(pts, rf.Points...)
				}
				if target, ok := ent.GetProperty("target"); ok {
					if dest := teleport.Get(target); dest != nil {
						if tpThing := CreateConfigTeleport(fmt.Sprintf("%s_%d", classname, modelIdx), pts, pos, dest); tpThing != nil {
							root.Things = append(root.Things, tpThing)
						}
					}
				}
			}
			continue
		}

		if externalBSPPath := q3.GetExternalBModelFileName(classname); len(externalBSPPath) > 0 {
			if cThing, err := things.CreateBSP(externalBSPPath, pos, classname); err != nil {
				fmt.Printf("warning on external bmodel %s: %v)\n", classname, err)
			} else {
				root.Things = append(root.Things, cThing)
			}
			continue
		}

		switch baseClass {
		case "worldspawn":
			// Ignored: it is the base map, geometry is already handled by worldModel
		case "info":
			if classname == "info_player_start" || classname == "info_player_deathmatch" {
				if !playerSpawned {
					q3.playerPos, q3.playerAngle = pos, 0.0
					if a, ok := ent.GetProperty("angle"); ok {
						angle, _ := lumps.ParseFloat(a)
						q3.playerAngle = angle * (math.Pi / 180.0)
					}
					playerSpawned = true
				} else {
					// We use remaining spawn points as Bot spawners
					if len(playersBot) == 0 {
						continue
					}
					player := playersBot[playersIdx%len(playersBot)]
					playersIdx++
					cThing, err := things.CreatePlayer(player.path, pos, player.name)
					if err == nil {
						root.Things = append(root.Things, cThing)
					} else {
						fmt.Printf("Warning BotSpawner: %s\n", err.Error())
					}
				}
			} else {
				// Invisible markers: teleports, deathmatch spawn points, patrol nodes.
				// TODO: Save them in a gameplay waypoint/spawnpoint list.
			}
		case "light":
			if cLight, err := lights.Create(ent, pos); err != nil {
				fmt.Printf("Warning can't create light: %s\n", err.Error())
			} else {
				root.Lights = append(root.Lights, cLight)
			}
		case "path":
			// Invisible markers: teleports, deathmatch spawn points, patrol nodes.
			// TODO: Save them in a gameplay waypoint/spawnpoint list.
		case "ambient":
			// TODO:
		case "func":
			// TODO:
		case "trigger":
		// TODO:
		case "target", "misc", "shooter":
		// TODO: ignore invisible targets and misc models for now
		default:
			thingPath := q3.GetModelFileName(classname)
			var cThing *config.Thing
			var err error
			if strings.HasSuffix(thingPath, "/") {
				cThing, err = things.CreatePlayer(thingPath, pos, classname)
			} else {
				cThing, err = things.Create(thingPath, pos, classname)
			}

			if err != nil {
				fmt.Printf("Warning can't create thing: %s\n", err.Error())
			} else {
				root.Things = append(root.Things, cThing)
			}
		}
	}
	if cVolumes, err := volumes.Create(mIdx, rawFaces); err != nil {
		fmt.Printf("Warning can't create faces: %s\n", err.Error())
	} else {
		root.Volumes = cVolumes
	}
	root.Lightmaps = q3.loadLightmaps()
	if sun := q3.shaders.GetSun(); sun != nil {
		root.Lights = append(root.Lights, sun)
	}
	return nil
}

// loadLightmaps reads Quake 3 BSP lightmap lump data and returns 128x128 RGBA lightmaps.
func (q3 *BSPReader) loadLightmaps() []*config.Lightmap {
	const lmWidth = 128
	const lmHeight = 128
	const rawSize = lmWidth * lmHeight * 3
	lump := q3.headers.Lumps[lumps.LumpLightmaps3]
	if lump.Length < rawSize {
		return nil
	}
	count := int(lump.Length) / rawSize
	if _, err := q3.rs.Seek(int64(lump.Offset), io.SeekStart); err != nil {
		return nil
	}
	out := make([]*config.Lightmap, 0, count)
	rgb := make([]byte, rawSize)
	for range count {
		if _, err := io.ReadFull(q3.rs, rgb); err != nil {
			break
		}
		rgba := make([]byte, lmWidth*lmHeight*4)
		for p := range lmWidth * lmHeight {
			src := p * 3
			dst := p * 4
			rgba[dst] = rgb[src]
			rgba[dst+1] = rgb[src+1]
			rgba[dst+2] = rgb[src+2]
			rgba[dst+3] = 255
		}
		out = append(out, &config.Lightmap{
			Width:  lmWidth,
			Height: lmHeight,
			Data:   rgba,
		})
	}
	return out
}

// Retrieve constructs and returns a populated config.Root object based on BSPReader state or an error if the process fails.
func (q3 *BSPReader) Retrieve() (*config.Root, error) {
	texManager := q3.GetTextures()
	cal := config.NewConfigCalibration()
	//cal.Auto = false
	//cal.OrthoSize = 32092
	//cal.LightCamY = 8000
	//cal.ZNearRoom = 0.1
	//cal.ZFarRoom = 16000
	cal.AspectRatio = 1.0

	scaleFactor := geometry.XYZ{X: 1, Y: 1, Z: 1}
	root := config.NewConfigRoot(cal, nil, nil, nil, scaleFactor, texManager)

	if err := q3.Build(root); err != nil {
		return nil, err
	}

	crosshair := common.NewSimpleCrosshair()
	texManager.AddDirect(crosshair.GetTexture())
	root.AddUIElement(crosshair.Create())

	playerAngle, playerPos := q3.GetPlayerInfo()
	root.Player = q3.createPlayer(root.Things, true, playerPos, playerAngle)

	return root, nil
}

// createPlayer constructs a configured player at the given position and angle.
// createPlayer optionally attaches third-person actions and model data from the available things.
func (q3 *BSPReader) createPlayer(things []*config.Thing, useThirdPerson bool, playerPos geometry.XYZ, playerAngle float64) *config.Player {
	player := config.NewConfigPlayer(playerPos, playerAngle, 100, 1200, 15, 50)

	player.GForce = GForce
	player.JumpForce = JumpForce
	player.Impulse = 0.13 //mod

	player.Flash.ZFar = 8192
	player.Flash.Intensity = 0.02
	player.Flash.Falloff = 2000
	player.Flash.OffsetX = 0.2
	player.Flash.OffsetY = 0.1
	player.Bobbing.SwayScale = 1.0 //mod 2.0
	player.Bobbing.SwayOffsetX = 50
	player.Bobbing.SwayOffsetY = -0.9
	player.Bobbing.MaxAmplitudeX = 5.0 // MAXIMUM EXCURSION: 12 units (approx. 20% of player height)
	player.Bobbing.MaxAmplitudeY = 5.5
	player.Bobbing.StrideLength = 0.07 //mod //0.0015 // FREQUENCY: 1000 * 0.0007 = 0.7 rad/frame.
	// breathing
	player.Bobbing.IdleAmpX = 0.9  //mod 0.9
	player.Bobbing.IdleAmpY = 0.9  //mod 0.9
	player.Bobbing.IdleDrift = 3.0 //2.0 - 0.01

	player.Bobbing.SpeedLerp = 0.30 // Instant reactivity to speed
	player.Bobbing.AmpLerp = 0.20
	player.Bobbing.ImpactMax = 1000.0
	player.Bobbing.ImpactScale = 0.02   // LANDING: 1000 * 0.02 = 20 units of vertical shake
	player.Bobbing.SpringTension = 0.20 // Stiffer spring (faster return)
	player.Bobbing.SpringDamping = 0.80
	player.Bobbing.TiltAmp = 0.05

	if useThirdPerson {
		for _, th := range things {
			if th.Kind == config.ThingEnemyDef && th.MultiElement3D != nil {
				player.Actions = th.Actions
				player.MultiElement3D = th.MultiElement3D
				break
			}
		}
	}

	player.Object = common.NewPlayer(player)
	return player
}
