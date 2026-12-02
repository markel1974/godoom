package dungeon

import (
	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/generators/common"
	"github.com/markel1974/godoom/mr_tech/geometry"
)

// Player represents an in-game entity with position and orientation in 2D space.
type Player struct {
	posX  float64
	posY  float64
	angle float64
}

// NewPlayer initializes and returns a new Player instance with the specified position and angle.
func NewPlayer(posX, posY, angle float64) *Player {
	return &Player{
		posX:  posX,
		posY:  posY,
		angle: angle,
	}
}

// Build creates and configures a new Player instance with predefined physical, visual, and motion attributes.
func (p *Player) Build() *config.Player {
	playerPos := geometry.XYZ{X: p.posX, Y: p.posY, Z: 0}
	player := config.NewConfigPlayer(playerPos, 0, PlayerMass, PlayerSpeed, PlayerRadius, PlayerHeight)
	player.Object = common.NewPlayer(player)
	player.GForce = GForce
	player.JumpForce = JumpForce
	player.Impulse = 0.1 //mod

	player.Flash.ZFar = 8192
	player.Flash.Intensity = 0.009
	player.Flash.Falloff = 500
	player.Flash.OffsetX = -0.2
	player.Flash.OffsetY = 0.2

	player.Bobbing.SwayScale = 1.0 //mod 2.0
	player.Bobbing.SwayOffsetX = 5
	player.Bobbing.SwayOffsetY = -1
	player.Bobbing.MaxAmplitudeX = 5.0 // MAXIMUM EXCURSION: 12 units (approx. 20% of player height)
	player.Bobbing.MaxAmplitudeY = 5.5
	player.Bobbing.StrideLength = 0.07 //mod //0.0015 // FREQUENCY: 1000 * 0.0007 = 0.7 rad/frame.
	//breathing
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

	return player
}
