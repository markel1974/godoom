package metrics

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/model/things"
)

const (
	flashAimDistance      = float32(512.0)
	minFlashShadowZNear   = float32(2.0)
	minFlashShadowFovMult = 1.15
	maxFlashShadowFovDeg  = 125.0
)

// Flashlight represents a structure for handling shadow-related transformations and projections in a rendering system.
type Flashlight struct {
	shadowWidth        int32
	shadowHeight       int32
	shadowAspect       float32
	shadowSpace        [16]float32
	shadowProj         [16]float32
	shadowView         [16]float32
	shadowViewLocal    [16]float32
	shadowProjPtr      *float32
	shadowSpacePtr     *float32
	shadowViewPtr      *float32
	shadowViewLocalPtr *float32

	hasAim   bool
	posViewX float32
	posViewY float32
	posViewZ float32
	aimX     float32
	aimY     float32
	aimZ     float32

	flash *things.Flash
}

// NewFlashlight creates and initializes a new Flashlight instance with a given Flash object and default shadow settings.
func NewFlashlight(flash *things.Flash) *Flashlight {
	m := &Flashlight{
		flash: flash,
	}
	m.shadowProjPtr = &m.shadowProj[0]
	m.shadowSpacePtr = &m.shadowSpace[0]
	m.shadowViewPtr = &m.shadowView[0]
	m.shadowViewLocalPtr = &m.shadowViewLocal[0]
	m.Rebuild(1024, 1024)
	return m
}

// GetShadowSize retrieves the width and height of the shadow map as two int32 values.
func (m *Flashlight) GetShadowSize() (int32, int32) {
	return m.shadowWidth, m.shadowHeight
}

// GetFlashAspect returns the aspect ratio of the shadow, calculated as the ratio of shadow width to shadow height.
func (m *Flashlight) GetFlashAspect() float32 {
	return m.shadowAspect
}

// GetShadowSpacePtr returns a pointer to the shadow space data buffer used for shadow matrix transformations.
func (m *Flashlight) GetShadowSpacePtr() *float32 {
	return m.shadowSpacePtr
}

// Rebuild updates shadow dimensions, calculates shadow aspect ratio, and refreshes shadow projection matrices.
func (m *Flashlight) Rebuild(width, height int32) {
	m.shadowWidth = 1024
	m.shadowHeight = 1024
	m.shadowAspect = 1.0
	m.flash.Rebuild(ndcRange)
	m.updateShadowProj()
}

// ComputeAim returns the view-space aim direction components paired with u_flashDir and the shadow camera target.
func (m *Flashlight) ComputeAim(flashOffsetX, flashOffsetY, flashSensitivity float32) (float32, float32, float32) {
	dirX := float32(m.flash.GetOffsetX()) - (flashOffsetX * flashSensitivity)
	dirY := float32(m.flash.GetOffsetY()) + (flashOffsetY * flashSensitivity)
	return dirX, dirY, -1.0
}

// ResolveOrigin returns the view-space flashlight origin computed by UpdateWithHand/UpdateWithAim if active,
// falling back to (flashOffsetX, flashOffsetY, 0) for callers using legacy Update.
func (m *Flashlight) ResolveOrigin(flashOffsetX, flashOffsetY float32) (float32, float32, float32) {
	if m.hasAim {
		return m.posViewX, m.posViewY, m.posViewZ
	}
	return flashOffsetX, flashOffsetY, 0.0
}

// ResolveAim returns the view-space aim direction computed by UpdateWithHand/UpdateWithAim if active,
// falling back to ComputeAim for callers using legacy Update or direct shading calls.
func (m *Flashlight) ResolveAim(flashOffsetX, flashOffsetY, flashSensitivity float32) (float32, float32, float32) {
	if m.hasAim {
		return m.aimX, m.aimY, m.aimZ
	}
	return m.ComputeAim(flashOffsetX, flashOffsetY, flashSensitivity)
}

// Update recalculates the shadow-space matrix using the main view matrix and flashlight offset values.
func (m *Flashlight) Update(mainView *Map, flashOffsetX, flashOffsetY, flashSensitivity float32) {
	m.hasAim = false
	m.createShadowSpace(mainView, flashOffsetX, flashOffsetY, flashOffsetX, flashOffsetY, flashSensitivity)
}

// UpdateWithAim recalculates the shadow-space matrix from origin (posX, posY, 0) while aiming using (aimX, aimY)
// inside the same view frame as mainView.
func (m *Flashlight) UpdateWithAim(mainView *Map, posOffsetX, posOffsetY, aimOffsetX, aimOffsetY, flashSensitivity float32) {
	m.UpdateWithHand(mainView, mainView, posOffsetX, posOffsetY, aimOffsetX, aimOffsetY, flashSensitivity)
}

// UpdateWithHand anchors the flashlight shadow frustum to handView while projecting its origin and aim target
// into the active cameraView space so switching camera arms keeps the flashlight attached to the player's hand.
func (m *Flashlight) UpdateWithHand(cameraView, handView *Map, posOffsetX, posOffsetY, aimOffsetX, aimOffsetY, flashSensitivity float32) {
	aimLocalX, aimLocalY, aimLocalZ := m.ComputeAim(aimOffsetX, aimOffsetY, flashSensitivity)
	if cameraView == handView {
		m.posViewX, m.posViewY, m.posViewZ = posOffsetX, posOffsetY, 0.0
		m.aimX, m.aimY, m.aimZ = aimLocalX, aimLocalY, aimLocalZ
	} else {
		wxPos, wyPos, wzPos := handView.TransformPointToWorld(posOffsetX, posOffsetY, 0.0)
		m.posViewX, m.posViewY, m.posViewZ = cameraView.TransformPointToView(wxPos, wyPos, wzPos)

		wxAim, wyAim, wzAim := handView.TransformPointToWorld(aimLocalX*flashAimDistance, aimLocalY*flashAimDistance, aimLocalZ*flashAimDistance)
		vxAim, vyAim, vzAim := cameraView.TransformPointToView(wxAim, wyAim, wzAim)
		const invAimDist = 1.0 / flashAimDistance
		m.aimX, m.aimY, m.aimZ = vxAim*invAimDist, vyAim*invAimDist, vzAim*invAimDist
	}
	m.hasAim = true
	m.createShadowSpace(handView, posOffsetX, posOffsetY, aimOffsetX, aimOffsetY, flashSensitivity)
}

// createShadowSpace computes the shadow-space matrix by integrating view and projection matrices for shadow mapping.
func (m *Flashlight) createShadowSpace(mainView *Map, posOffsetX, posOffsetY, aimOffsetX, aimOffsetY, flashSensitivity float32) {
	// Local ShadowLight Space aligned identically to main shader's flashSpotDir
	posViewX, posViewY, posViewZ := posOffsetX, posOffsetY, float32(0.0)
	aimX, aimY, aimZ := m.ComputeAim(aimOffsetX, aimOffsetY, flashSensitivity)
	targetX, targetY, targetZ := aimX*flashAimDistance, aimY*flashAimDistance, aimZ*flashAimDistance

	ffX, ffY, ffZ := normalize(targetX-posViewX, targetY-posViewY, targetZ-posViewZ)
	upX, upY, upZ := float32(0.0), float32(1.0), float32(0.0)
	if math.Abs(float64(ffY)) > 0.999 {
		upX, upY, upZ = 0.0, 0.0, -1.0
	}
	rrX, rrY, rrZ := normalize(crossProduct(ffX, ffY, ffZ, upX, upY, upZ))
	uuX, uuY, uuZ := crossProduct(rrX, rrY, rrZ, ffX, ffY, ffZ)

	tLocX := -dotProduct(rrX, rrY, rrZ, posViewX, posViewY, posViewZ)
	tLocY := -dotProduct(uuX, uuY, uuZ, posViewX, posViewY, posViewZ)
	tLocZ := dotProduct(ffX, ffY, ffZ, posViewX, posViewY, posViewZ)

	m.shadowViewLocal[0] = rrX
	m.shadowViewLocal[1] = uuX
	m.shadowViewLocal[2] = -ffX
	m.shadowViewLocal[3] = 0
	m.shadowViewLocal[4] = rrY
	m.shadowViewLocal[5] = uuY
	m.shadowViewLocal[6] = -ffY
	m.shadowViewLocal[7] = 0
	m.shadowViewLocal[8] = rrZ
	m.shadowViewLocal[9] = uuZ
	m.shadowViewLocal[10] = -ffZ
	m.shadowViewLocal[11] = 0
	m.shadowViewLocal[12] = tLocX
	m.shadowViewLocal[13] = tLocY
	m.shadowViewLocal[14] = tLocZ
	m.shadowViewLocal[15] = 1

	MatrixMultiply4x4Ptr(m.shadowViewPtr, m.shadowViewLocalPtr, mainView.GetViewPtr())
	MatrixMultiply4x4Ptr(m.shadowSpacePtr, m.shadowProjPtr, m.shadowViewPtr)
}

// updateShadowProj updates the shadow projection matrix based on the flashlight's field of view, aspect ratio, and z-planes.
func (m *Flashlight) updateShadowProj() {
	fovDeg := m.flash.GetFovDeg()
	shadowFovDeg := m.flash.GetShadowFovDeg()
	if fovDeg > 0 && shadowFovDeg < fovDeg*minFlashShadowFovMult {
		shadowFovDeg = fovDeg * minFlashShadowFovMult
	}
	if shadowFovDeg > maxFlashShadowFovDeg {
		shadowFovDeg = maxFlashShadowFovDeg
	}
	shadowFov := float32(1.0 / math.Tan((shadowFovDeg*math.Pi/180.0)/2.0))
	if shadowFov <= 0 || math.IsNaN(float64(shadowFov)) || math.IsInf(float64(shadowFov), 0) {
		shadowFov = float32(m.flash.GetShadowFovScale())
	}

	zNearFlash := float32(m.flash.GetZNear())
	if zNearFlash < minFlashShadowZNear {
		zNearFlash = minFlashShadowZNear
	}
	zFarFlash := float32(m.flash.GetZFar())
	if falloff := float32(m.flash.GetFalloff()); falloff > 0 {
		effectiveFar := falloff * 1.15
		if effectiveFar > zNearFlash+16.0 && effectiveFar < zFarFlash {
			zFarFlash = effectiveFar
		}
	}
	if zFarFlash <= zNearFlash+1.0 {
		zFarFlash = zNearFlash + 1.0
	}
	diffZ := zNearFlash - zFarFlash
	m.shadowProj[0] = shadowFov
	m.shadowProj[1] = 0
	m.shadowProj[2] = 0
	m.shadowProj[3] = 0
	m.shadowProj[4] = 0
	m.shadowProj[5] = shadowFov
	m.shadowProj[6] = 0
	m.shadowProj[7] = 0
	m.shadowProj[8] = 0
	m.shadowProj[9] = 0
	m.shadowProj[10] = (zFarFlash + zNearFlash) / diffZ
	m.shadowProj[11] = -1
	m.shadowProj[12] = 0
	m.shadowProj[13] = 0
	m.shadowProj[14] = (2 * zFarFlash * zNearFlash) / diffZ
	m.shadowProj[15] = 0
}
