package things

import (
	"math"
	"strings"
	"sync"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/ithing"
	"github.com/markel1974/godoom/mr_tech/model/lights"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

// Player represents a controllable entity with movement, physics, and gameplay-related properties.
type Player struct {
	angleSin       float64
	angleCos       float64
	pitch          float64
	pitchState     float64
	pitchMin       float64
	pitchMax       float64
	pitchSens      float64
	ducking        bool
	lightIntensity float64
	bobbing        *Bobbing
	flash          *Flash
	weapon         *Weapon
	visible        bool
	debug          bool
	vol            *volumes.Volume
	things         IThingHandler
	cfg            *config.Player
	wasGrounded    bool
	preImpactVz    float64
	keysMu         sync.RWMutex
	keys           map[string]bool
	aimResolver    func() (geometry.XYZ, bool)
	firstPerson    bool
	*Base
}

func noopAimResolver() (geometry.XYZ, bool) {
	return geometry.XYZ{}, false
}

// NewPlayer creates and initializes a new Player entity using the provided configuration, world, and things.
// It ensures the player is placed in a valid sector and properly configures position, angle, and other properties.
// Returns the initialized Player or an error if the player's sector is not found or configuration fails.
func NewPlayer(things IThingHandler, c *config.Player, vol *volumes.Volume, debug bool) *Player {
	player := &Player{
		things:         things,
		cfg:            c,
		vol:            vol,
		pitch:          0,
		pitchState:     0,
		weapon:         nil,
		bobbing:        NewBobbing(c.Bobbing),
		flash:          NewFlash(c.Flash),
		lightIntensity: 0.0039,
		debug:          debug,
		pitchMin:       -5.0,
		pitchMax:       5.0,
		pitchSens:      0.05,
		visible:        true,
		keys:           make(map[string]bool),
		aimResolver:    noopAimResolver,
		firstPerson:    false,
	}
	return player
}

// SetAimResolver registers a callback returning a 3D world reticle aim target (and true when active).
func (pr *Player) SetAimResolver(fn func() (geometry.XYZ, bool)) {
	pr.aimResolver = fn
}

// Initialize initializes the Player instance and prepares it for operation, returning an error if initialization fails.
func (pr *Player) Initialize() error {
	pr.Base = NewBase(pr.things, pr.cfg.Thing)
	if err := pr.Prepare(pr, pr.vol); err != nil {
		return err
	}
	pr.GetSolver().SetPrepareHooks(pr.beforePrepare, pr.afterPrepare)
	pr.GetSolver().SetApplyHook(pr.afterApply)
	pr.cfg.Thing.OnBind(pr)
	entity := pr.GetEntity()
	entity.SetKeepUpright(true)
	entity.MoveTo(pr.cfg.Position.X, pr.cfg.Position.Y, pr.cfg.Position.Z)
	pr.SetAngle(pr.cfg.Angle)
	return nil
}

// IsActive determines whether the Player instance is currently active, returning true if active, otherwise false.
func (pr *Player) IsActive() bool {
	return true
}

// SetVisible sets whether the player is visible.
func (pr *Player) SetVisible(visible bool) {
	pr.visible = visible
}

// IsVisible determines whether the Player instance is currently visible.
func (pr *Player) IsVisible() bool {
	return pr.visible
}

// GetHash returns 0 while the player is hidden, otherwise delegates to Base.GetHash.
func (pr *Player) GetHash() uint64 {
	if !pr.visible {
		return 0
	}
	return pr.Base.GetHash()
}

// IsEqual reports whether other is the same Player instance.
func (pr *Player) IsEqual(other ithing.IThing) bool {
	if v, ok := other.(*Player); ok && pr == v {
		return true
	}
	return false
}

func (pr *Player) SetWeapon(weapon *Weapon) {
	pr.weapon = weapon
}

// Jump attempts to make the enemy leap with the given horizontal movement and vertical scaling, reporting success.
func (pr *Player) Jump(leapX float64, leapY float64, zFactor float64) bool {
	if pr.Base.Jump(pr, leapX, leapY, zFactor) {
		if pr.cfg.Object != nil {
			pr.cfg.Object.SetState(config.EnemyStateJump)
		}
		return true
	}
	return false
}

// FireHitscan performs a raycast to detect the first intersecting object within a specified direction and range.
func (pr *Player) FireHitscan(id string, pos geometry.XYZ, force float64, dirX, dirY, dirZ float64) {
	pr.Base.FireHitscan(pr, id, pos, force, dirX, dirY, dirZ)
	if pr.cfg.Object != nil {
		pr.cfg.Object.SetState(config.EnemyStateAttack)
	}
}

// LaunchObject spawns a bullet at the specified position, angle, and pitch using predefined physical parameters.
func (pr *Player) LaunchObject(throwableIndex int, onCollision config.CollisionFunc, onImpact config.ImpactFunc, pos geometry.XYZ, angle, pitch, speed float64) {
	pr.things.CreateThrowable(pr, throwableIndex, onCollision, onImpact, pr.GetLocation(), pos, angle, pitch, speed)
	if pr.cfg.Object != nil {
		pr.cfg.Object.SetState(config.EnemyStateAttack)
	}
}

// PostMessage sends the provided ThingEvent to the Player's inbox channel for processing.
func (pr *Player) PostMessage(ec *ithing.ThingEvent) {
	pr.inbox <- ec
}

func (pr *Player) beforePrepare() {
	pr.GetEntity().StopAngular()
	pr.Base.beforePrepare()
}

func (pr *Player) afterPrepare() {
	entity := pr.GetEntity()
	pr.wasGrounded = entity.IsOnGround()
	pr.preImpactVz = entity.GetVz()
}

// StagePrepare prepares the stage for the Player by invoking the StagePrepare method of its Base.
func (pr *Player) StagePrepare(session uint64) {
	pr.Base.StagePrepare(session)
}

// StartLoop initializes and starts a concurrent processing loop for handling incoming events and player state updates.
func (pr *Player) StartLoop() {
	go func() {
		for {
			select {
			case evt := <-pr.inbox:
				switch evt.GetKind() {
				case ithing.StageThinking:
					pr.StageThinking(evt.GetCoords())
				case ithing.StageCompute:
					//p.StageCompute()
				case ithing.StageResolve:
					pr.StageResolve()
				case ithing.StageApply:
					pr.StageApply()
				}
				evt.Done()
			case <-pr.done:
				return
			}
		}
	}()
}

// GetLight retrieves the light object associated with the Player.
func (pr *Player) GetLight() *lights.Light {
	return nil
}

// AddAngle adjusts the player's current angle by the specified value in radians, updating related trigonometric properties.
func (pr *Player) AddAngle(angle float64) {
	pr.SetAngle(pr.angle + angle)
}

// SetAngle updates the player's orientation angle and recalculates the sine and cosine of the angle.
func (pr *Player) SetAngle(angle float64) {
	pr.Base.SetAngle(angle)
	pr.angleSin = math.Sin(pr.angle)
	pr.angleCos = math.Cos(pr.angle)
}

// GetAngleFull returns the sine and cosine of the current angle of the Player as two float64 values.
func (pr *Player) GetAngleFull() (float64, float64) {
	return pr.angleSin, pr.angleCos
}

// SetPitch adjusts the player's pitch angle within the allowed range, affecting vertical view orientation.
func (pr *Player) SetPitch(y float64) {
	pr.pitchState = geometry.ClampF(pr.pitchState-(y*pr.pitchSens), pr.pitchMin, pr.pitchMax)
	pr.pitch = pr.pitchState
}

// SetPitchOptions configures the minimum, maximum, and sensitivity values for pitch adjustment.
func (pr *Player) SetPitchOptions(min, max, sens float64) {
	pr.pitchMin = min
	pr.pitchMax = max
	pr.pitchSens = sens
}

// Move applies a directional impulse to the player based on input flags (up, down, left, right) and a given impulse magnitude.
func (pr *Player) Move(impulse float64, up, down, left, right bool) {
	if !up && !down && !left && !right {
		return
	}
	var fx, fy float64
	if up {
		fx += pr.angleCos
		fy += pr.angleSin
	}
	if down {
		fx -= pr.angleCos
		fy -= pr.angleSin
	}
	if left {
		fx += pr.angleSin
		fy -= pr.angleCos
	}
	if right {
		fx -= pr.angleSin
		fy += pr.angleCos
	}
	if mag := math.Sqrt(fx*fx + fy*fy); mag > 0 {
		// Vettore direzione puro (Normalizzato)
		dirX := fx / mag
		dirY := fy / mag
		pr.MoveTowards(dirX, dirY, pr.maxSpeed*impulse, pr.maxSpeed)

		if pr.cfg.Object != nil {
			pr.cfg.Object.SetState(config.EnemyStateWalk)
		}
	} else if pr.cfg.Object != nil {
		pr.cfg.Object.SetState(config.EnemyStateIdle)
	}
}

// SetJump applies an upward force to make the Player jump.
func (pr *Player) SetJump(multi bool) {
	factor := 1.0
	if multi {
		factor = 0.2
		pr.GetEntity().SetOnGround(true)
	}
	if pr.Jump(0, 0, factor) {
		pr.bobbing.InjectVerticalImpulse(1.5)
	}
}

// SetDucking toggles the player's ducking state between true and false.
func (pr *Player) SetDucking() {
	entity := pr.GetEntity()
	pr.ducking = !pr.ducking
	if pr.ducking {
		entity.SetSize(entity.GetWidth(), entity.GetHeight(), entity.GetDepth()*0.5)
		if pr.cfg.Object != nil {
			pr.cfg.Object.SetState(config.EnemyStateKneel)
		}
		//p.pos.Z -= p.entity.GetDepth() * 0.25
	} else {
		//p.pos.Z += p.entity.GetDepth() * 0.25
		entity.SetSize(entity.GetWidth(), entity.GetHeight(), entity.GetDepth()*2.0)
		if pr.cfg.Object != nil {
			pr.cfg.Object.SetState(config.EnemyStateIdle)
		}
	}
}

// GetFlash retrieves the flash instance associated with the Player.
func (pr *Player) GetFlash() *Flash {
	return pr.flash
}

// GetBob retrieves the current bobbing values of the Player as three float64 components (x, y, z).
func (pr *Player) GetBob() (float64, float64, float64) {
	return pr.bobbing.Get()
}

// GetSway retrieves the flashlight's current state as two float64 values.
func (pr *Player) GetSway() (float64, float64, float64) {
	return pr.bobbing.GetSway()
}

// GetTilt returns the player's bobbing tilt scaled by horizontal speed, suppressing idle drift when nearly still.
func (pr *Player) GetTilt() float64 {
	entity := pr.GetEntity()
	rawTilt := pr.bobbing.GetTilt()
	// Calcoliamo la velocità reale sul piano
	vx, vy := entity.GetVx(), entity.GetVy()
	currentSpeed := math.Sqrt(vx*vx + vy*vy)
	// Creiamo la maschera (Ratio), il tilt è al 100% già quando siamo a mezza velocità
	ratio := currentSpeed / (pr.maxSpeed * 0.5)
	if ratio > 1.0 {
		ratio = 1.0
	} else if ratio < 0.05 {
		// Dead-zone: Ignoriamo le micro-vibrazioni del solutore PGS quando siamo "fermi"
		ratio = 0.0
	}
	// Applichiamo la maschera, da fermo, ratio sarà 0.0 annullando idle-drift.
	return rawTilt * ratio
}

// GetVisualPosition calculates and returns the player's visual position as X, Y, and Z coordinates.
func (pr *Player) GetVisualPosition() (float64, float64, float64) {
	ent := pr.GetEntity()
	visualX, visualY, visualZ := ent.GetCenter()
	visualZ -= ent.GetDepth() * 0.5
	angleSin, angleCos := pr.GetAngleFull()
	bobX, bobY, _ := pr.GetBob()
	visualZ += pr.getEyeHeight(ent) + bobY + pr.bobbing.GetJump()
	rightX := angleSin
	rightY := -angleCos
	visualX += bobX * rightX
	visualY += bobX * rightY
	return visualX, visualY, visualZ
	//const forwardFactor = 5
	//fwdX, fwdY := angleCos, angleSin
	//w, _, d := ent.GetSize()
	//fwd := forwardFactor * math.Max(w, d)
	//return visualX - fwd*fwdX, visualY - fwd*fwdY, visualZ
}

// GetLightIntensity retrieves the current light intensity value associated with the player.
func (pr *Player) GetLightIntensity() float64 {
	return pr.lightIntensity
}

// SetLightIntensity sets the light intensity level for the Player instance.
func (pr *Player) SetLightIntensity(lightIntensity float64) {
	pr.lightIntensity = lightIntensity
}

// GetPitch returns the current pitch angle of the Player as a float64 value.
func (pr *Player) GetPitch() float64 {
	return pr.pitch
}

// HasThinking determines if the Player instance has a thinking function assigned. Returns true if it is set.
func (pr *Player) HasThinking() bool {
	return true
}

// StageThinking updates the player's internal state based on the provided x, y, and z coordinates.
func (pr *Player) StageThinking(playerX float64, playerY float64, playerZ float64) {
	//
}

// afterApply updates post-physics player state, including landing bobbing response and weapon timing.
func (pr *Player) afterApply() {
	const calibrationFPS = 60.0

	entity := pr.GetEntity()

	if !pr.wasGrounded && entity.IsOnGround() && pr.preImpactVz < 0.0 {
		// Inietta la velocità terminale reale calcolata dall'integratore per schiacciare la molla
		pr.bobbing.InjectVerticalImpulse(pr.preImpactVz)
	}

	dt := entity.GetDt()
	fps := float64(rigid_body.GetFps())
	frameMaxSpeed := pr.maxSpeed * 3.0 / calibrationFPS
	vX, vY := entity.GetVx(), entity.GetVy()
	rawSpeed := math.Sqrt(vX*vX + vY*vY)

	pr.bobbing.Compute(calibrationFPS, fps, dt, frameMaxSpeed, rawSpeed)

	if pr.weapon != nil {
		pr.weapon.Update(dt)
	}

	if rawSpeed < frameMaxSpeed {
		if pr.cfg.Object != nil {
			if pr.cfg.Object.GetState() == config.EnemyStateRun || pr.cfg.Object.GetState() == config.EnemyStateWalk {
				pr.cfg.Object.SetState(config.EnemyStateIdle)
			}
		}
	}
}

// StageApply processes the physics-related updates for the entity, including ground detection and velocity adjustments.
func (pr *Player) StageApply() {
	pr.Base.StageApply()
}

// Throw creates and spawns a projectile at a position based on the player's orientation and camera position.
func (pr *Player) Throw(throwableIndex int, speed float64) {
	camX, camY, camZ := pr.GetVisualPosition()
	entity := pr.GetEntity()
	diameter := entity.GetWidth()
	spawnX := camX + (pr.angleCos * diameter)
	spawnY := camY + (pr.angleSin * diameter)
	spawnZ := camZ - (pr.getEyeHeight(entity) * 0.5)
	spawnPos := geometry.XYZ{X: spawnX, Y: spawnY, Z: spawnZ}
	pr.LaunchObject(throwableIndex, pr.onCollision, pr.onImpact, spawnPos, pr.angle, -pr.pitch, speed)
	if pr.cfg.Object != nil {
		pr.cfg.Object.SetState(config.EnemyStateAttack)
	}
}

// Fire triggers a hitscan shot aligned with the active camera reticle target (when resolved) or along player look.
// Returns true if a shot was successfully fired, or false if prevented by fire rate or ammo.
func (pr *Player) Fire(id string) bool {
	if pr.weapon == nil {
		return false
	}
	if !pr.weapon.Fire() {
		return false
	}
	camX, camY, camZ := pr.GetVisualPosition()
	spawnPos := geometry.XYZ{X: camX, Y: camY, Z: camZ}
	if target, ok := pr.aimResolver(); ok {
		dirX, dirY, dirZ := pr.aimDirTo(spawnPos, target)
		pr.FireHitscan(id, spawnPos, pr.weapon.GetForce(), dirX, dirY, dirZ)
		if pr.cfg.Object != nil {
			pr.cfg.Object.SetState(config.EnemyStateShoot)
		}
		return true
	}
	dirX, dirY, dirZ := pr.forwardAimDir()
	pr.FireHitscan(id, spawnPos, pr.weapon.GetForce(), dirX, dirY, dirZ)
	if pr.cfg.Object != nil {
		pr.cfg.Object.SetState(config.EnemyStateShoot)
	}
	return true
}

// FireAt triggers a hitscan shot from the player's visual muzzle origin directly toward target.
func (pr *Player) FireAt(id string, target geometry.XYZ) bool {
	if pr.weapon == nil {
		return false
	}
	if !pr.weapon.Fire() {
		return false
	}
	camX, camY, camZ := pr.GetVisualPosition()
	spawnPos := geometry.XYZ{X: camX, Y: camY, Z: camZ}
	dirX, dirY, dirZ := pr.aimDirTo(spawnPos, target)
	pr.FireHitscan(id, spawnPos, pr.weapon.GetForce(), dirX, dirY, dirZ)
	return true
}

// Reload initiates a reload of the player's weapon.
func (pr *Player) Reload() bool {
	if pr.weapon != nil {
		if pr.weapon.Reload() {
			pr.cfg.Object.SetState(config.EnemyStateReload)
			return true
		}
	}
	return false
}

// GetWeapon returns the equipped Weapon instance for the player.
func (pr *Player) GetWeapon() *Weapon {
	return pr.weapon
}

// GiveKey adds keyId to the player's key inventory.
func (pr *Player) GiveKey(keyId string) {
	k := strings.ToLower(strings.TrimSpace(keyId))
	if k == "" {
		return
	}
	pr.keysMu.Lock()
	if pr.keys == nil {
		pr.keys = make(map[string]bool)
	}
	pr.keys[k] = true
	pr.keysMu.Unlock()
}

// HasKey reports whether the player currently carries keyId.
func (pr *Player) HasKey(keyId string) bool {
	k := strings.ToLower(strings.TrimSpace(keyId))
	if k == "" {
		return true
	}
	pr.keysMu.RLock()
	has := pr.keys[k]
	pr.keysMu.RUnlock()
	return has
}

// Use activates the closest activatable thing along the player's view ray.
// Use returns true if a target was found and successfully activated.
func (pr *Player) Use() bool {
	const useDistance = 96.0
	camX, camY, camZ := pr.GetVisualPosition()
	pitchRad := -pr.pitch
	dirX := pr.angleCos * math.Cos(pitchRad)
	dirY := pr.angleSin * math.Cos(pitchRad)
	dirZ := math.Sin(pitchRad)

	var closestThing ithing.IThing
	pr.things.QueryRay(camX, camY, camZ, dirX, dirY, dirZ, useDistance, func(object aabb.IObject, distance float64) (float64, bool) {
		other, ok := object.(ithing.IThing)
		if !ok || pr.IsEqual(other) {
			return useDistance, false
		}
		if other.PartHasParent() {
			if !other.IsPhysicsFree() {
				if owner := other.PartRoot(); owner != nil && pr.IsEqual(owner) {
					return useDistance, false
				}
			}
		}
		closestThing = other
		return distance, true
	})

	if act, ok := closestThing.(IActivatable); ok {
		return act.Activate(pr)
	}
	return false
}

// getEyeHeight computes the eye height of the player by considering their base height and ducking state.
func (pr *Player) getEyeHeight(ent *rigid_body.Entity) float64 {
	if pr.ducking {
		return ent.GetDepth() * 0.25
	}
	return ent.GetDepth() * 0.95
}

// aimDirTo returns the normalized direction from origin to target, or the player's forward aim if too close.
func (pr *Player) aimDirTo(origin, target geometry.XYZ) (float64, float64, float64) {
	dx := target.X - origin.X
	dy := target.Y - origin.Y
	dz := target.Z - origin.Z
	distSq := dx*dx + dy*dy + dz*dz
	if distSq > 1e-8 {
		invDist := 1.0 / math.Sqrt(distSq)
		return dx * invDist, dy * invDist, dz * invDist
	}
	return pr.forwardAimDir()
}

// forwardAimDir returns the player's normalized forward aim direction from current yaw and pitch.
func (pr *Player) forwardAimDir() (float64, float64, float64) {
	pitchRad := -pr.pitch
	return pr.angleCos * math.Cos(pitchRad), pr.angleSin * math.Cos(pitchRad), math.Sin(pitchRad)
}
