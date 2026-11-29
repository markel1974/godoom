package engine

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/model/things"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
)

//TDDO tuning camera negli spazi stretti, allineamento mira/camera in 3ª persona

// HFov represents the horizontal field of view in radians.
// VFov represents the vertical field of view in radians.
// NearZ defines the near clipping plane distance in a 3D view.
const (
	HFov  = 0.73
	VFov  = 0.2
	NearZ = 1e-4
)

// IRaycaster defines the interface for testing line-of-sight rays against solid triangle soup faces.
type IRaycaster interface {
	QueryRaySolid(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist float64) (hitDist float64, nx, ny, nz float64, hit bool)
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
	lightIntensity  float64
	location        *volumes.Volume
	swayX           float64
	swayY           float64
	swaySensitivity float64
	front           *aabb.Frustum
	rear            *aabb.Frustum
	arm             *SpringLimb
	raycaster       IRaycaster
	arms            []*SpringLimb
	armsIdx         int
}

// NewViewMatrix creates and returns a new instance of ViewMatrix with the preset camera arms.
func NewViewMatrix() *ViewMatrix {
	vi := &ViewMatrix{
		front: aabb.NewFrustum(),
		rear:  aabb.NewFrustum(),
	}
	vi.arms = []*SpringLimb{
		NewSpringLimb(DefaultFirstPersonConfig()),
		NewSpringLimb(DefaultOverShoulderConfig()),
		NewSpringLimb(DefaultThirdPersonConfig()),
		NewSpringLimb(DefaultWideChaseConfig()),
		NewSpringLimb(DefaultCinematicLowConfig()),
		NewSpringLimb(DefaultTopDownConfig()),
		NewSpringLimb(DefaultFrontCamConfig()),
	}
	vi.armsIdx = 0
	vi.arm = vi.arms[vi.armsIdx]
	return vi
}

// Setup assigns the raycaster used by the view matrix and returns nil.
func (vi *ViewMatrix) Setup(raycaster IRaycaster) error {
	vi.raycaster = raycaster
	return nil
}

// GetSpringArm returns the currently active SpringLimb camera controller.
func (vi *ViewMatrix) GetSpringArm() *SpringLimb {
	return vi.arm
}

// ToggleArm cycles the active view arm across all configured camera presets.
func (vi *ViewMatrix) ToggleArm() {
	prev := vi.arm
	vi.armsIdx++
	if vi.armsIdx >= len(vi.arms) {
		vi.armsIdx = 0
	}
	vi.arm = vi.arms[vi.armsIdx]
	if prev.initialized && prev.cfg.YawOffset == vi.arm.cfg.YawOffset {
		vi.arm.Reset(prev.currentPos.X, prev.currentPos.Y, prev.currentPos.Z, prev.currentYaw, prev.currentPitch, prev.currentRoll)
		vi.arm.currentDist = prev.currentDist
	} else {
		vi.arm.initialized = false
	}
}

// Update updates the ViewMatrix's position, orientation, sector, and lighting based on the given ThingPlayer's state.
func (vi *ViewMatrix) Update(player *things.Player) {
	vi.location = player.GetLocation()
	vi.lightIntensity = player.GetLightIntensity()
	vi.swayX, vi.swayY, vi.swaySensitivity = player.GetSway()
	// Post-Sync ViewMatrix
	dt := player.GetEntity().GetDt()
	if dt <= 0.0 {
		dt = 1.0 / 60.0
	}
	vi.arm.UpdateFromPlayer(dt, player, vi.raycaster)
}

// TranslateXY applies a translation and rotation to a given (x, y) point relative to the ViewMatrix's position and orientation.
// It returns the translated local coordinates (lx, ly) and the transformed coordinates (tx, tz) in the view space.
func (vi *ViewMatrix) TranslateXY(x float64, y float64) (float64, float64, float64, float64) {
	// 1. Translation relative to the ViewMatrix
	arm := vi.arm
	lx := x - arm.currentPos.X
	ly := y - arm.currentPos.Y
	// 2. Rotation in View Space
	tx := (lx * arm.currentAngleSin) - (ly * arm.currentAngleCos)
	tz := (lx * arm.currentAngleCos) + (ly * arm.currentAngleSin)
	return lx, ly, tx, tz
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
