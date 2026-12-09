package engine

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/ithing"
	"github.com/markel1974/godoom/mr_tech/model/things"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
)

// HFov represents the horizontal field of view in radians.
// VFov represents the vertical field of view in radians.
// NearZ defines the near clipping plane distance in a 3D view.
// DefaultAimMaxDistance defines the maximum reticle convergence trace distance.
const (
	HFov                  = 0.73
	VFov                  = 0.2
	NearZ                 = 1e-4
	DefaultAimMaxDistance = 4096.0
)

// IRaycaster defines the interface for testing line-of-sight rays against solid triangle soup faces.
type IRaycaster interface {
	QueryRaySolid(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist float64) (hitDist float64, nx, ny, nz float64, hit bool)
}

// IThingsRaycaster defines the spatial ray-query contract for targetable game things.
type IThingsRaycaster interface {
	QueryRay(oX, oY, oZ, dirX, dirY, dirZ float64, maxDistance float64, callback func(object aabb.IObject, distance float64) (float64, bool))
}

// ShortestAngleDelta computes the shortest angular difference from angle 'from' to angle 'to' in [-pi, pi].
func ShortestAngleDelta(from, to float64) float64 {
	diff := math.Mod(to-from, 2*math.Pi)
	if diff < -math.Pi {
		diff += 2 * math.Pi
	} else if diff > math.Pi {
		diff -= 2 * math.Pi
	}
	return diff
}

// ViewMatrix represents a view configuration with position, orientation, zoom level, and lighting intensity for rendering.
type ViewMatrix struct {
	lightIntensity       float64
	location             *volumes.Volume
	swayX                float64
	swayY                float64
	swaySensitivity      float64
	front                *aabb.Frustum
	rear                 *aabb.Frustum
	arm                  *SpringLimb
	raycaster            IRaycaster
	arms                 []*SpringLimb
	armsIdx              int
	armSniper            *SpringLimb
	firstPerson          *SpringLimb
	vehicle              *things.Vehicle // Current vehicle being followed (nil if not in vehicle)
	vehicleFreeLookYaw   float64
	vehicleFreeLookPitch float64
	vehicleFreeLook      bool
	vehicleFreeLookTimer float64
}

// NewViewMatrix creates and returns a new instance of ViewMatrix with the preset camera arms.
func NewViewMatrix() *ViewMatrix {
	vi := &ViewMatrix{
		front:       aabb.NewFrustum(),
		rear:        aabb.NewFrustum(),
		firstPerson: NewSpringLimb(DefaultFirstPersonConfig()),
	}
	vi.arms = []*SpringLimb{
		vi.firstPerson,
		NewSpringLimb(DefaultOverShoulderConfig()),
		NewSpringLimb(DefaultThirdPersonConfig()),
		NewSpringLimb(DefaultWideChaseConfig()),
		NewSpringLimb(DefaultCinematicLowConfig()),
		NewSpringLimb(DefaultTopDownConfig()),
		NewSpringLimb(DefaultFrontCamConfig()),
	}
	vi.armsIdx = 0
	vi.arm = vi.arms[vi.armsIdx]
	vi.armSniper = NewSpringLimb(DefaultSniperConfig())
	return vi
}

// Setup assigns the raycaster used by the view matrix and returns nil.
func (vi *ViewMatrix) Setup(raycaster IRaycaster) error {
	vi.raycaster = raycaster
	return nil
}

// GetView retrieves the X, Y, and Z coordinates of the ViewMatrix's position as a tuple of three float64 values.
func (vi *ViewMatrix) GetView() (float64, float64, float64) {
	return vi.arm.GetPos()
}

// GetAngleFull returns the sine and cosine of the ViewMatrix's angle as two float64 values.
func (vi *ViewMatrix) GetAngleFull() (float64, float64) {
	return vi.arm.GetAngleFull()
}

// GetAngle retrieves the current yaw angle (orientation) of the ViewMatrix in radians.
func (vi *ViewMatrix) GetAngle() float64 {
	return vi.arm.GetAngle()
}

// GetRoll returns the roll angle of the ViewMatrix, representing its sideways tilt in radians.
func (vi *ViewMatrix) GetRoll() float64 {
	return vi.arm.GetRoll()
}

// GetPitch retrieves the pitch value of the ViewMatrix, representing its vertical orientation angle in radians.
func (vi *ViewMatrix) GetPitch() float64 {
	return vi.arm.GetPitch()
}

// ZDistance calculates the distance between the given value and the Z-coordinate of the ViewMatrix's position.
func (vi *ViewMatrix) ZDistance(v float64) float64 {
	return vi.arm.ZDistance(v)
}

// GetLightIntensity retrieves the light intensity property of the ViewMatrix as a float64 value.
func (vi *ViewMatrix) GetLightIntensity() float64 {
	return vi.lightIntensity
}

// GetLocation retrieves the Volume instance associated with the ViewMatrix.
func (vi *ViewMatrix) GetLocation() *volumes.Volume {
	return vi.location
}

// GetSway returns the horizontal and vertical sway values of the ViewMatrix as two float64 values.
func (vi *ViewMatrix) GetSway() (float64, float64, float64) {
	return vi.swayX, vi.swayY, vi.swaySensitivity
}

// GetSway32 returns the horizontal sway, vertical sway, and sway sensitivity as float32 values.
func (vi *ViewMatrix) GetSway32() (float32, float32, float32) {
	return float32(vi.swayX), float32(vi.swayY), float32(vi.swaySensitivity)
}

// GetFrustum computes and returns the front and rear frustums of the ViewMatrix based on the provided matrices.
func (vi *ViewMatrix) GetFrustum(f [16]float32, r [16]float32) (*aabb.Frustum, *aabb.Frustum) {
	return vi.front.Rebuild(f), vi.rear.Rebuild(r)
}

// GetFrontFrustum computes and returns the front frustum based on the given 4x4 view-projection matrix.
func (vi *ViewMatrix) GetFrontFrustum(f [16]float32) *aabb.Frustum {
	return vi.front.Rebuild(f)
}

// GetRearFrustum rebuilds and returns the rear frustum using the provided 4x4 column-major matrix.
func (vi *ViewMatrix) GetRearFrustum(r [16]float32) *aabb.Frustum {
	return vi.rear.Rebuild(r)
}

// TranslateXY applies a translation and rotation to a given (x, y) point relative to the ViewMatrix's position and orientation.
// It returns the translated local coordinates (lx, ly) and the transformed coordinates (tx, tz) in the view space.
func (vi *ViewMatrix) TranslateXY(x float64, y float64) (float64, float64, float64, float64) {
	// Translation relative to the ViewMatrix
	arm := vi.arm
	lx := x - arm.currentPos.X
	ly := y - arm.currentPos.Y
	// Rotation in View Space
	tx := (lx * arm.currentAngleSin) - (ly * arm.currentAngleCos)
	tz := (lx * arm.currentAngleCos) + (ly * arm.currentAngleSin)
	return lx, ly, tx, tz
}

// GetZoom returns the current smoothed optical magnification factor (>= 1.0 by default).
func (vi *ViewMatrix) GetZoom() float64 {
	return vi.arm.GetZoom()
}

// GetSensitivityScale returns the active mouse sensitivity multiplier for the current camera mode.
func (vi *ViewMatrix) GetSensitivityScale() float64 {
	return vi.arm.GetSensitivityScale()
}

// GetForwardDir returns the normalized 3D world look vector matching the rendered camera direction.
func (vi *ViewMatrix) GetForwardDir() (float64, float64, float64) {
	sinY, cosY := vi.GetAngleFull()
	viewPitch := -vi.GetPitch()
	cosP := math.Cos(viewPitch)
	return cosY * cosP, sinY * cosP, math.Sin(viewPitch)
}

// ComputeAimTarget traces along the active camera center reticle past the player's muzzle plane
// and returns the 3D world point hit by solid geometry or dynamic things. Returns false when
// the camera looks back toward the player (e.g. front showcase cam).
func (vi *ViewMatrix) ComputeAimTarget(player *things.Player, solidRaycaster IRaycaster, thingsRaycaster IThingsRaycaster, maxDistance float64) (geometry.XYZ, bool) {
	if math.Abs(ShortestAngleDelta(0, vi.arm.cfg.YawOffset)) > math.Pi*0.5 {
		return geometry.XYZ{}, false
	}
	if maxDistance <= 0.0 {
		maxDistance = DefaultAimMaxDistance
	}

	camX, camY, camZ := vi.GetView()
	dirX, dirY, dirZ := vi.GetForwardDir()
	muzzleX, muzzleY, muzzleZ := player.GetVisualPosition()

	fwdOffset := (muzzleX-camX)*dirX + (muzzleY-camY)*dirY + (muzzleZ-camZ)*dirZ
	if fwdOffset < 0.0 {
		fwdOffset = 0.0
	}

	rayX := camX + dirX*fwdOffset
	rayY := camY + dirY*fwdOffset
	rayZ := camZ + dirZ*fwdOffset

	closestDist := maxDistance
	if thingsRaycaster != nil {
		thingsRaycaster.QueryRay(rayX, rayY, rayZ, dirX, dirY, dirZ, closestDist, func(object aabb.IObject, distance float64) (float64, bool) {
			other, ok := object.(ithing.IThing)
			if !ok || player.IsEqual(other) {
				return closestDist, false
			}
			if other.PartHasParent() {
				if !other.IsPhysicsFree() {
					if owner := other.PartRoot(); owner != nil && player.IsEqual(owner) {
						return closestDist, false
					}
				}
			}
			meshDist := distance
			if dHit, _, okHit := other.IntersectRay(rayX, rayY, rayZ, dirX, dirY, dirZ, distance+128.0); okHit {
				meshDist = dHit
			}
			if meshDist < closestDist {
				closestDist = meshDist
				return closestDist, true
			}
			return closestDist, false
		})
	}
	if solidRaycaster != nil {
		if solidDist, _, _, _, hit := solidRaycaster.QueryRaySolid(rayX, rayY, rayZ, dirX, dirY, dirZ, closestDist); hit && solidDist < closestDist {
			closestDist = solidDist
		}
	}

	return geometry.XYZ{X: rayX + dirX*closestDist, Y: rayY + dirY*closestDist, Z: rayZ + dirZ*closestDist}, true
}

// Update updates the ViewMatrix's position, orientation, sector, and lighting based on the given ThingPlayer's state.
func (vi *ViewMatrix) Update(player *things.Player) {
	vi.location = player.GetLocation()
	vi.lightIntensity = player.GetLightIntensity()
	vi.swayX, vi.swayY, vi.swaySensitivity = player.GetSway()
	// Post-Sync ViewMatrix
	// Prefer the entity's cinematic dt
	dt := player.GetEntity().GetDt()
	if dt <= 0.0 {
		dt = GetFixedDt()
	}
	// If in vehicle, update from vehicle state instead of player.
	if vi.vehicle != nil {
		centerX, centerY, centerZ := vi.vehicle.GetCenter()
		yaw := vi.vehicle.GetYaw()
		pitch := vi.vehicle.GetPitch()
		roll := vi.vehicle.GetRoll()
		speed := vi.vehicle.GetSpeed()
		if vi.vehicleFreeLook {
			decay := dt
			if speed > 10.0 {
				decay *= 2.0
			}
			vi.vehicleFreeLookTimer -= decay
			if vi.vehicleFreeLookTimer <= 0.0 {
				vi.vehicleFreeLookTimer = 0.0
				recenter := math.Exp(-4.0 * dt)
				vi.vehicleFreeLookYaw *= recenter
				vi.vehicleFreeLookPitch *= recenter
				if math.Abs(vi.vehicleFreeLookYaw) < 0.002 && math.Abs(vi.vehicleFreeLookPitch) < 0.002 {
					vi.vehicleFreeLookYaw = 0.0
					vi.vehicleFreeLookPitch = 0.0
					vi.vehicleFreeLook = false
				}
			}
		}
		vi.arm.UpdateFromVehicle(dt, geometry.XYZ{X: centerX, Y: centerY, Z: centerZ}, yaw, pitch, roll, speed, yaw+vi.vehicleFreeLookYaw, pitch+vi.vehicleFreeLookPitch, vi.vehicleFreeLook, vi.raycaster)
		return
	}
	vi.firstPerson.UpdateFromPlayer(dt, player, vi.raycaster)
	if vi.arm != vi.firstPerson {
		vi.arm.UpdateFromPlayer(dt, player, vi.raycaster)
	}
}

// SetVehicle sets the current vehicle to follow (nil to clear).
func (vi *ViewMatrix) SetVehicle(veh *things.Vehicle) {
	vi.vehicle = veh
	vi.vehicleFreeLook = false
	vi.vehicleFreeLookYaw = 0.0
	vi.vehicleFreeLookPitch = 0.0
	vi.vehicleFreeLookTimer = 0.0
}

// AddVehicleFreeLook applies mouse look deltas as smooth offsets while in a vehicle and schedules recentering.
func (vi *ViewMatrix) AddVehicleFreeLook(deltaYaw, deltaPitch float64) {
	if vi.vehicle == nil {
		return
	}
	vi.vehicleFreeLookYaw += deltaYaw
	if vi.vehicleFreeLookYaw > math.Pi {
		vi.vehicleFreeLookYaw -= 2.0 * math.Pi
	} else if vi.vehicleFreeLookYaw < -math.Pi {
		vi.vehicleFreeLookYaw += 2.0 * math.Pi
	}
	vi.vehicleFreeLookPitch += deltaPitch
	if vi.vehicleFreeLookPitch > 1.2 {
		vi.vehicleFreeLookPitch = 1.2
	} else if vi.vehicleFreeLookPitch < -1.2 {
		vi.vehicleFreeLookPitch = -1.2
	}
	vi.vehicleFreeLook = true
	vi.vehicleFreeLookTimer = 1.5
}

// UpdateFromVehicle updates the ViewMatrix from vehicle state for vehicle-follow camera mode.
func (vi *ViewMatrix) UpdateFromVehicle(dt float64, vehicleCenter geometry.XYZ, vehicleYaw, vehiclePitch, vehicleRoll float64, speed float64, freeLookYaw, freeLookPitch float64, useFreeLook bool, raycaster IRaycaster) {
	if vi.arm == nil {
		return
	}
	vi.arm.UpdateFromVehicle(dt, vehicleCenter, vehicleYaw, vehiclePitch, vehicleRoll, speed, freeLookYaw, freeLookPitch, useFreeLook, raycaster)
}

// IsFirstPerson reports whether the first-person camera arm is currently active.
func (vi *ViewMatrix) IsFirstPerson() bool {
	return vi.arm == vi.firstPerson
}

// ToggleToFirstPerson switches to the first-person camera arm.
func (vi *ViewMatrix) ToggleToFirstPerson() {
	if vi.arm == vi.firstPerson {
		return
	}
	// Find the index of first-person in arms array.
	for i, arm := range vi.arms {
		if arm == vi.firstPerson {
			vi.armsIdx = i
			vi.switchArm(vi.firstPerson)
			return
		}
	}
}

// IsSniper reports whether the precision sniper camera arm is currently active.
func (vi *ViewMatrix) IsSniper() bool {
	return vi.arm == vi.armSniper
}

// ToggleArm cycles the active view arm across all classic camera presets (excluding sniper scope).
func (vi *ViewMatrix) ToggleArm() {
	nextIdx := vi.armsIdx + 1
	if nextIdx >= len(vi.arms) {
		nextIdx = 0
	}
	vi.armsIdx = nextIdx
	vi.switchArm(vi.arms[vi.armsIdx])
}

// ToggleSniper toggles between precision sniper-scope mode and the active classic view arm.
func (vi *ViewMatrix) ToggleSniper() {
	if vi.arm == vi.armSniper {
		vi.switchArm(vi.arms[vi.armsIdx])
		return
	}
	vi.switchArm(vi.armSniper)
}

// switchArm changes the active spring limb to target, preserving compatible camera state and current zoom.
func (vi *ViewMatrix) switchArm(target *SpringLimb) {
	prev := vi.arm
	vi.arm = target
	if prev.initialized && prev.cfg.YawOffset == vi.arm.cfg.YawOffset {
		vi.arm.Reset(prev.currentPos.X, prev.currentPos.Y, prev.currentPos.Z, prev.currentYaw, prev.currentPitch, prev.currentRoll)
		vi.arm.currentDist = prev.currentDist
	} else {
		vi.arm.initialized = false
	}
	vi.arm.currentZoom = prev.currentZoom
}
