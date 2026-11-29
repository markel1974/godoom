package engine

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/things"
)

// SpringLimb maintains smoothed camera position, orientation, arm distance, zoom, and obstruction state.
type SpringLimb struct {
	cfg             *SpringLimbConfig
	currentDist     float64
	currentPos      geometry.XYZ
	currentYaw      float64
	currentPitch    float64
	currentRoll     float64
	currentAngleSin float64
	currentAngleCos float64
	currentZoom     float64
	initialized     bool
	hitWall         bool
}

func effectiveZoom(z float64) float64 {
	if z <= 0.0 {
		return 1.0
	}
	return z
}

// NewSpringLimb creates a SpringLimb using cfg and initializes its current distance and zoom factor.
func NewSpringLimb(cfg *SpringLimbConfig) *SpringLimb {
	return &SpringLimb{
		cfg:         cfg,
		currentDist: cfg.TargetArmLength,
		currentZoom: effectiveZoom(cfg.ZoomFactor),
	}
}

// GetPos returns the current X, Y, and Z coordinates of the spring limb.
func (sa *SpringLimb) GetPos() (float64, float64, float64) {
	return sa.currentPos.X, sa.currentPos.Y, sa.currentPos.Z
}

// GetAngleFull returns the sine and cosine of the current yaw angle, in that order.
func (sa *SpringLimb) GetAngleFull() (float64, float64) {
	return sa.currentAngleSin, sa.currentAngleCos
}

// GetAngle returns the current yaw angle of the spring limb.
func (sa *SpringLimb) GetAngle() float64 {
	return sa.currentYaw
}

// GetRoll returns the current roll angle of the spring limb.
func (sa *SpringLimb) GetRoll() float64 {
	return sa.currentRoll
}

// GetPitch returns the limb's current pitch angle.
func (sa *SpringLimb) GetPitch() float64 {
	return sa.currentPitch
}

// ZDistance returns the difference between v and the limb's current Z position.
func (sa *SpringLimb) ZDistance(v float64) float64 {
	return v - sa.currentPos.Z
}

// SetConfig replaces the spring limb configuration used for subsequent updates.
func (sa *SpringLimb) SetConfig(cfg *SpringLimbConfig) {
	sa.cfg = cfg
}

// SetMode updates the camera mode in the spring limb configuration.
func (sa *SpringLimb) SetMode(mode CameraMode) {
	sa.cfg.Mode = mode
}

// Reset sets the current position and orientation, restores target arm length, and clears wall collision state.
func (sa *SpringLimb) Reset(x, y, z, yaw, pitch, roll float64) {
	sa.currentPos.X = x
	sa.currentPos.Y = y
	sa.currentPos.Z = z
	sa.currentYaw = yaw
	sa.currentPitch = pitch
	sa.currentRoll = roll
	sa.currentAngleSin = math.Sin(yaw)
	sa.currentAngleCos = math.Cos(yaw)
	sa.currentDist = sa.cfg.TargetArmLength
	sa.currentZoom = effectiveZoom(sa.cfg.ZoomFactor)
	sa.initialized = true
	sa.hitWall = false
}

// IsHitWall reports whether the spring limb is currently retracted due to a wall obstruction.
func (sa *SpringLimb) IsHitWall() bool {
	return sa.hitWall
}

// GetCurrentDistance returns the current arm distance after lag, speed stretch, and collision adjustment.
func (sa *SpringLimb) GetCurrentDistance() float64 {
	return sa.currentDist
}

// GetZoom returns the current smoothed optical zoom factor.
func (sa *SpringLimb) GetZoom() float64 {
	return sa.currentZoom
}

// GetSensitivityScale returns the active mouse sensitivity multiplier for this camera mode.
func (sa *SpringLimb) GetSensitivityScale() float64 {
	if sa.cfg.MouseSensitivityScale <= 0.0 {
		return 1.0
	}
	return sa.cfg.MouseSensitivityScale
}

func (sa *SpringLimb) updateZoom(dt float64) {
	targetZoom := effectiveZoom(sa.cfg.ZoomFactor)
	if sa.cfg.ZoomLagSpeed > 0.0 && dt > 0.0 && sa.initialized {
		zAlpha := 1.0 - math.Exp(-sa.cfg.ZoomLagSpeed*dt)
		if zAlpha > 1.0 {
			zAlpha = 1.0
		}
		sa.currentZoom += (targetZoom - sa.currentZoom) * zAlpha
	} else {
		sa.currentZoom = targetZoom
	}
}

// UpdateFromPlayer updates the spring limb camera state from the player's visual pose, velocity, and collision rays.
func (sa *SpringLimb) UpdateFromPlayer(dt float64, player *things.Player, raycaster IRaycaster) {
	if sa.cfg.Mode == CameraModeFirstPerson {
		sa.currentPos.X, sa.currentPos.Y, sa.currentPos.Z = player.GetVisualPosition()
		sa.currentYaw = player.GetAngle()
		pitch := player.GetPitch()
		if sa.cfg.PitchMax > sa.cfg.PitchMin {
			pitch = geometry.ClampF(pitch, sa.cfg.PitchMin, sa.cfg.PitchMax)
		}
		sa.currentPitch = pitch
		sa.currentAngleSin, sa.currentAngleCos = player.GetAngleFull()
		sa.currentRoll = player.GetTilt()
		sa.currentDist = 0.0
		sa.hitWall = false
		sa.updateZoom(dt)
		sa.initialized = true
		return
	}
	ent := player.GetEntity()
	pX, pY, pZ := ent.GetCenter()
	// Place target origin at player feet
	pZ -= ent.GetDepth() * 0.5
	yaw := player.GetAngle()
	pitch := player.GetPitch()
	vx, vy, vz := ent.GetVelocity()
	speed := math.Sqrt(vx*vx + vy*vy + vz*vz)
	sa.currentRoll = 0.0
	sa.update(dt, pX, pY, pZ, yaw, pitch, speed, raycaster)
}

// UpdateFromVehicle updates the spring limb from vehicle position, motion, and optional free-look orientation.
func (sa *SpringLimb) UpdateFromVehicle(dt float64, vehicleCenter geometry.XYZ, vehicleYaw, vehiclePitch, vehicleRoll float64, speed float64, freeLookYaw, freeLookPitch float64, useFreeLook bool, raycaster IRaycaster) {
	yaw := vehicleYaw
	pitch := vehiclePitch
	if useFreeLook {
		yaw = freeLookYaw
		pitch = freeLookPitch
	}
	sa.currentRoll = vehicleRoll
	sa.update(dt, vehicleCenter.X, vehicleCenter.Y, vehicleCenter.Z, yaw, pitch, speed, raycaster)
}

// update advances the spring limb camera toward the target pose, applying lag, speed stretch, and collision clipping.
func (sa *SpringLimb) update(dt float64, targetX, targetY, targetZ float64, targetYaw, targetPitch float64, speed float64, raycaster IRaycaster) {
	targetYaw += sa.cfg.YawOffset
	targetPitch += sa.cfg.PitchOffset
	if sa.cfg.PitchMax > sa.cfg.PitchMin {
		targetPitch = geometry.ClampF(targetPitch, sa.cfg.PitchMin, sa.cfg.PitchMax)
	}

	if !sa.initialized {
		sa.currentYaw = targetYaw
		sa.currentPitch = targetPitch
		sa.currentDist = sa.cfg.TargetArmLength
	}

	// Rotation Lag
	if sa.cfg.RotationLagSpeed > 0.0 && dt > 0.0 && sa.initialized {
		rAlpha := 1.0 - math.Exp(-sa.cfg.RotationLagSpeed*dt)
		if rAlpha > 1.0 {
			rAlpha = 1.0
		}
		sa.currentYaw += ShortestAngleDelta(sa.currentYaw, targetYaw) * rAlpha
		sa.currentPitch += (targetPitch - sa.currentPitch) * rAlpha
	} else {
		sa.currentYaw = targetYaw
		sa.currentPitch = targetPitch
	}

	// Compute View Vectors (engine pitch sign matches Player.Fire and Map.createProjView: viewPitch = -currentPitch).
	viewPitch := -sa.currentPitch
	sinYaw := math.Sin(sa.currentYaw)
	cosYaw := math.Cos(sa.currentYaw)
	sinPitch := math.Sin(viewPitch)
	cosPitch := math.Cos(viewPitch)

	fwdX := cosPitch * cosYaw
	fwdY := cosPitch * sinYaw
	fwdZ := sinPitch

	rightX := sinYaw
	rightY := -cosYaw

	upX := -sinPitch * cosYaw
	upY := -sinPitch * sinYaw
	upZ := cosPitch

	// Compute Pivot Start Position
	pivotX := targetX + sa.cfg.TargetOffset.X
	pivotY := targetY + sa.cfg.TargetOffset.Y
	pivotZ := targetZ + sa.cfg.TargetOffset.Z

	// Apply socket offset (right / up), clamped against walls so shoulder offsets cannot clip inside corridor walls.
	offX := sa.cfg.SocketOffset.X*rightX + sa.cfg.SocketOffset.Z*upX
	offY := sa.cfg.SocketOffset.X*rightY + sa.cfg.SocketOffset.Z*upY
	offZ := sa.cfg.SocketOffset.Z * upZ
	if raycaster != nil {
		offLenSq := offX*offX + offY*offY + offZ*offZ
		if offLenSq > 1e-8 {
			offLen := math.Sqrt(offLenSq)
			invOff := 1.0 / offLen
			hitDist, _, _, _, hit := raycaster.QueryRaySolid(pivotX, pivotY, pivotZ, offX*invOff, offY*invOff, offZ*invOff, offLen+sa.cfg.ProbeMargin)
			if hit {
				safeOff := hitDist - sa.cfg.ProbeMargin
				if safeOff < 0.0 {
					safeOff = 0.0
				}
				if safeOff < offLen {
					scale := safeOff * invOff
					offX *= scale
					offY *= scale
					offZ *= scale
				}
			}
		}
	}
	startX := pivotX + offX
	startY := pivotY + offY
	startZ := pivotZ + offZ

	// Desired Arm Length (with speed stretch for vehicles)
	desiredArm := sa.cfg.TargetArmLength
	if sa.cfg.SpeedStretchFactor > 0.0 && speed > 0.0 {
		desiredArm += speed * sa.cfg.SpeedStretchFactor
	}

	// Anti-Clip Raycast towards the Triangle Soup
	// Boom direction points backwards from the forward gaze
	backDirX := -fwdX
	backDirY := -fwdY
	backDirZ := -fwdZ

	blockedDist := desiredArm
	sa.hitWall = false

	if raycaster != nil && desiredArm > 0.0 {
		hitDist, _, _, _, hit := raycaster.QueryRaySolid(startX, startY, startZ, backDirX, backDirY, backDirZ, desiredArm)
		if hit {
			safeDist := hitDist - sa.cfg.ProbeMargin
			if safeDist < sa.cfg.MinArmLength {
				safeDist = sa.cfg.MinArmLength
			}
			blockedDist = safeDist
			sa.hitWall = true
		}
	}

	// Distance Spring
	// If obstructed, pull camera in INSTANTLY to guarantee zero clipping
	// When unobstructed, smoothly spring back out to desired arm length
	if blockedDist < sa.currentDist {
		sa.currentDist = blockedDist
	} else if sa.cfg.PositionLagSpeed > 0.0 && dt > 0.0 && sa.initialized {
		dAlpha := 1.0 - math.Exp(-sa.cfg.PositionLagSpeed*dt)
		if dAlpha > 1.0 {
			dAlpha = 1.0
		}
		sa.currentDist += (blockedDist - sa.currentDist) * dAlpha
	} else {
		sa.currentDist = blockedDist
	}

	// Calculate Final Camera Position
	targetCamX := startX + backDirX*sa.currentDist
	targetCamY := startY + backDirY*sa.currentDist
	targetCamZ := startZ + backDirZ*sa.currentDist

	// Position Lag (for smooth car inertia / camera breathing)
	if sa.cfg.PositionLagSpeed > 0.0 && dt > 0.0 && sa.initialized && !sa.hitWall {
		pAlpha := 1.0 - math.Exp(-sa.cfg.PositionLagSpeed*dt)
		if pAlpha > 1.0 {
			pAlpha = 1.0
		}
		sa.currentPos.X += (targetCamX - sa.currentPos.X) * pAlpha
		sa.currentPos.Y += (targetCamY - sa.currentPos.Y) * pAlpha
		sa.currentPos.Z += (targetCamZ - sa.currentPos.Z) * pAlpha
	} else {
		sa.currentPos.X = targetCamX
		sa.currentPos.Y = targetCamY
		sa.currentPos.Z = targetCamZ
	}

	sa.updateZoom(dt)
	sa.currentAngleSin = sinYaw
	sa.currentAngleCos = cosYaw

	sa.initialized = true
}
