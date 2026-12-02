package metrics

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/engine"
	"github.com/markel1974/godoom/mr_tech/model/things"
)

// Map represents a data structure used to manage orthographic settings, transformations, and camera projections.
type Map struct {
	orthoSize  float32
	roomZNear  float32
	roomZFar   float32
	lightCamY  float32
	mapCenterX float32
	mapCenterZ float32

	view       [16]float32
	proj       [16]float32
	invView    [16]float32
	viewPtr    *float32
	projPtr    *float32
	invViewPtr *float32

	mainView     [16]float32
	roomProj     [16]float32
	roomView     [16]float32
	roomSpace    [16]float32
	mainViewPtr  *float32
	roomProjPtr  *float32
	roomViewPtr  *float32
	roomSpacePtr *float32
	roomReady    bool
}

// NewMap creates and initializes a new Map instance with default settings and returns a pointer to it.
func NewMap() *Map {
	m := &Map{
		view:    [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1},
		proj:    [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1},
		invView: [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1},
	}
	m.viewPtr = &m.view[0]
	m.projPtr = &m.proj[0]
	m.invViewPtr = &m.invView[0]

	m.mainViewPtr = &m.mainView[0]
	m.roomProjPtr = &m.roomProj[0]
	m.roomViewPtr = &m.roomView[0]
	m.roomSpacePtr = &m.roomSpace[0]
	m.SetOrthoSize(float32(640), 0.0, 8192.0)
	m.SetCenter(0.0, 0.0, 0.0)
	return m
}

// GetScale2d calculates and returns the horizontal and vertical scale factors for a 2D scene based on window dimensions.
func (m *Map) GetScale2d(width, height int32) (float32, float32) {
	aspect := float32(width) / float32(height)
	scaleX := (ndcRange / aspect) * float32(engine.HFov)
	scaleY := ndcRange * float32(engine.VFov)
	return scaleX, scaleY
}

// GetScale3d calculates and returns the 3D scaling factors along the X and Y axes based on aspect ratio and vertical FOV.
func (m *Map) GetScale3d(width, height int32, aspectRatio float32, fovVerticalDegrees float32) (float32, float32) {
	// Window aspect ratio (e.g. 1280/960 = 1.333)
	aspect := float32(width) / float32(height)
	// Vertical Field of View (75.0 is the Quake/Retro standard for 4:3 screens)
	// On 16:9 screens, if it appears too "zoomed in", increase to 80 or 90.
	//const fovVerticalDegrees = 80.0
	fovYRad := (fovVerticalDegrees * math.Pi) / 180.0
	// Base focal length derived from field of view angle
	focal := float32(1.0 / math.Tan(float64(fovYRad)/2.0))
	// Canonical OpenGL mapping (Perspective Projection)
	// The Y axis uses pure focal length. The X axis is corrected (divided) by the aspect ratio.
	scaleY := focal * aspectRatio
	scaleX := focal / aspect
	return scaleX, scaleY
}

// GetOrthoSize returns the orthographic size of the map.
func (m *Map) GetOrthoSize() float32 {
	return m.orthoSize
}

// GetProjPtr returns a pointer to the projection matrix of the map.
func (m *Map) GetProjPtr() *float32 {
	return m.projPtr
}

// GetProjMatrix returns a pointer to the projection matrix without copying.
func (m *Map) GetProjMatrix() *[16]float32 {
	return &m.proj
}

// GetViewPtr returns a pointer to the view matrix stored in the Map structure.
func (m *Map) GetViewPtr() *float32 {
	return m.viewPtr
}

// GetViewMatrix returns the current 4x4 view matrix components in order.
func (m *Map) GetViewMatrix() (float32, float32, float32, float32, float32, float32, float32, float32, float32, float32, float32, float32, float32, float32, float32, float32) {
	p := &m.view
	return p[0], p[1], p[2], p[3], p[4], p[5], p[6], p[7], p[8], p[9], p[10], p[11], p[12], p[13], p[14], p[15]
}

// GetInvViewMatrix returns a pointer to the inverse view matrix without copying.
func (m *Map) GetInvViewMatrix() (float32, float32, float32, float32, float32, float32, float32, float32, float32, float32, float32, float32, float32, float32, float32, float32) {
	p := &m.invView
	return p[0], p[1], p[2], p[3], p[4], p[5], p[6], p[7], p[8], p[9], p[10], p[11], p[12], p[13], p[14], p[15]
}

// GetInvViewMatrixCSM returns selected inverse view matrix components for cascaded shadow mapping.
func (m *Map) GetInvViewMatrixCSM() (float32, float32, float32, float32, float32, float32) {
	p := &m.invView
	return p[8], p[9], p[10], p[12], p[13], p[14]
}

// GetProjInverseScale returns projection matrix values and inverse scale factors used for SSAO calculations.
func (m *Map) GetProjInverseScale() (float32, float32, float32, float32) {
	p0, p5, p10, p14 := m.proj[0], m.proj[5], m.proj[10], m.proj[14]
	if p0 == 0 {
		p0 = 1
	}
	if p5 == 0 {
		p5 = 1
	}
	invP0 := 1.0 / p0
	invP5 := 1.0 / p5
	return p10, p14, invP0, invP5
}

// TransformDirectionToView transforms a normalized 3D direction vector into the view space and computes its squared length.
func (m *Map) TransformDirectionToView(normLx, normLy, normLz float32) (float32, float32, float32, float32) {
	lvX := m.view[0]*normLx + m.view[4]*normLy + m.view[8]*normLz
	lvY := m.view[1]*normLx + m.view[5]*normLy + m.view[9]*normLz
	lvZ := m.view[2]*normLx + m.view[6]*normLy + m.view[10]*normLz
	lenSq := lvX*lvX + lvY*lvY + lvZ*lvZ
	return lvX, lvY, lvZ, lenSq
}

// TransformDirectionNormalizedToView transforms a direction vector into view space and normalizes the result.
func (m *Map) TransformDirectionNormalizedToView(dx, dy, dz float32) (float32, float32, float32) {
	vx, vy, vz, lenSq := m.TransformDirectionToView(dx, dy, dz)
	if lenSq > 1e-12 {
		invLen := float32(1.0 / math.Sqrt(float64(lenSq)))
		return vx * invLen, vy * invLen, vz * invLen
	}
	return vx, vy, vz
}

// TransformPointToView transforms a 3D world-space position into camera view space.
func (m *Map) TransformPointToView(x, y, z float32) (float32, float32, float32) {
	vx := m.view[0]*x + m.view[4]*y + m.view[8]*z + m.view[12]
	vy := m.view[1]*x + m.view[5]*y + m.view[9]*z + m.view[13]
	vz := m.view[2]*x + m.view[6]*y + m.view[10]*z + m.view[14]
	return vx, vy, vz
}

// TransformPointToWorld transforms a 3D view-space position into world space using the inverse view matrix.
func (m *Map) TransformPointToWorld(x, y, z float32) (float32, float32, float32) {
	wx := m.invView[0]*x + m.invView[4]*y + m.invView[8]*z + m.invView[12]
	wy := m.invView[1]*x + m.invView[5]*y + m.invView[9]*z + m.invView[13]
	wz := m.invView[2]*x + m.invView[6]*y + m.invView[10]*z + m.invView[14]
	return wx, wy, wz
}

// ComputeLightAttenuation precomputes the squared effective radius and inverse attenuation scale for a light.
func ComputeLightAttenuation(intensity, falloff float32) (effectiveRadiusSq, invScale float32) {
	if falloff < 1.0 {
		falloff = 1.0
	}
	if intensity < 0.1 {
		intensity = 0.1
	}
	scale := falloff * intensity
	invScale = float32(1.0) / scale
	effectiveRadius := float32(4.605) * scale
	return effectiveRadius * effectiveRadius, invScale
}

// GetInvViewPtr returns a pointer to the inverse view matrix of the map as a float32.
func (m *Map) GetInvViewPtr() *float32 {
	return m.invViewPtr
}

// GetRoomZNear retrieves the near clipping plane value used for the room's projection matrix.
func (m *Map) GetRoomZNear() float32 {
	return m.roomZNear
}

// GetRoomZFar retrieves the far clipping plane distance for the room projection matrix.
func (m *Map) GetRoomZFar() float32 {
	return m.roomZFar
}

// GetLightCamY returns the Y-coordinate of the light camera position.
func (m *Map) GetLightCamY() float32 {
	return m.lightCamY
}

// GetMapCenterX returns the X-coordinate of the map center stored in the Map structure.
func (m *Map) GetMapCenterX() float32 {
	return m.mapCenterX
}

// GetMapCenterZ returns the Z-coordinate of the map's center point.
func (m *Map) GetMapCenterZ() float32 {
	return m.mapCenterZ
}

// GetRoomSpacePtr returns a pointer to the room space matrix.
func (m *Map) GetRoomSpacePtr() *float32 {
	return m.roomSpacePtr
}

// GetMainViewPtr returns a pointer to the main view matrix of the map as a float32.
func (m *Map) GetMainViewPtr() *float32 {
	return m.mainViewPtr
}

func (m *Map) GetOrigin() (float32, float32, float32, float32, float32, float32, float32, float32, float32) {
	inv := &m.invView
	return inv[0], inv[1], inv[2], inv[4], inv[5], inv[6], inv[12], inv[13], inv[14]
}

// SetOrthoSize sets the orthographic size, near plane, and far plane values and updates the room projection matrix.
func (m *Map) SetOrthoSize(orthoSize, zNearRoom, zFarRoom float32) {
	if orthoSize <= 0 {
		orthoSize = 1.0
	}
	m.orthoSize = orthoSize
	m.roomZNear = zNearRoom
	m.roomZFar = zFarRoom
	m.updateRoomProj(m.orthoSize, m.roomZNear, m.roomZFar)
}

// SetCenter updates the map's center coordinates (cx, cz) and light camera height (lightCamY), and refreshes the room view.
func (m *Map) SetCenter(cx float32, cz float32, lightCamY float32) {
	if m.roomReady && m.mapCenterX == cx && m.mapCenterZ == cz && m.lightCamY == lightCamY {
		return
	}
	m.mapCenterX = cx
	m.lightCamY = lightCamY
	m.mapCenterZ = cz
	m.updateRoomView(m.mapCenterX, m.lightCamY, m.mapCenterZ)
}

// SetCenterSnapped quantizes (cx, cz) to the room shadow tile texel grid and skips redundant matrix rebuilds.
func (m *Map) SetCenterSnapped(cx, cy, cz float32, tileRes float32) {
	if tileRes < 32 {
		tileRes = 1024
	}
	ortho := m.orthoSize
	texel := (2.0 * ortho) / tileRes
	if texel <= 1e-4 {
		texel = 1.0
	}
	snapX := float32(math.Floor(float64(cx/texel)+0.5)) * texel
	snapZ := float32(math.Floor(float64(cz/texel)+0.5)) * texel
	m.SetCenter(snapX, snapZ, m.lightCamY)
}

// Update updates the room space and projection-view matrices using the provided view matrix and scaling factors.
func (m *Map) Update(vi *engine.ViewMatrix, scaleX float32, scaleY float32) {
	viX, viY, viZ := vi.GetView()
	angleSinY, angleCosY := vi.GetAngleFull()
	m.updateView(viX, viY, viZ, angleSinY, angleCosY, -vi.GetPitch(), vi.GetRoll(), scaleX, scaleY, true)
}

// UpdateFromPlayer updates the view and projection-view matrices directly from the player's visual pose.
func (m *Map) UpdateFromPlayer(player *things.Player, scaleX float32, scaleY float32) {
	px, py, pz := player.GetVisualPosition()
	angleSinY, angleCosY := player.GetAngleFull()
	m.updateView(px, py, pz, angleSinY, angleCosY, -player.GetPitch(), player.GetTilt(), scaleX, scaleY, false)
}

// updateView transforms game-space pose coordinates into OpenGL space and rebuilds view/projection matrices.
func (m *Map) updateView(viX, viY, viZ, angleSinY, angleCosY, pitch, roll float64, scaleX, scaleY float32, includeRoomSpace bool) {
	glX, glY, glZ := float32(viX), float32(viZ), float32(-viY) // Spatial mapping for OpenGL (X, Z, -Y)
	sinY, cosY := float32(angleSinY), float32(angleCosY)
	if includeRoomSpace {
		m.createRoomSpace(glX, glY, glZ, sinY, cosY)
	}
	m.createProjView(glX, glY, glZ, sinY, cosY, pitch, roll, scaleX, scaleY)
}

// CreateRoomSpace configures the main view matrix using the provided ViewMatrix instance to establish room spatial mapping.
func (m *Map) createRoomSpace(glX, glY, glZ float32, sinY, cosY float32) {
	var fX, fY, fZ float32 = cosY, 0.0, -sinY
	var rX, rY, rZ float32 = -fZ, 0.0, fX
	var uX, uY, uZ float32 = 0.0, 1.0, 0.0

	m.mainView[0] = rX
	m.mainView[1] = uX
	m.mainView[2] = -fX
	m.mainView[3] = 0
	m.mainView[4] = rY
	m.mainView[5] = uY
	m.mainView[6] = -fY
	m.mainView[7] = 0
	m.mainView[8] = rZ
	m.mainView[9] = uZ
	m.mainView[10] = -fZ
	m.mainView[11] = 0
	m.mainView[12] = -dotProduct(rX, rY, rZ, glX, glY, glZ)
	m.mainView[13] = -dotProduct(uX, uY, uZ, glX, glY, glZ)
	m.mainView[14] = dotProduct(fX, fY, fZ, glX, glY, glZ)
	m.mainView[15] = 1
}

// CreateProjView computes and updates projection, view, and inverse view matrices for 3D rendering.
// It uses the provided view matrix and scaling factors for calculations and returns the matrices.
func (m *Map) createProjView(glX, glY, glZ float32, sinY, cosY float32, pitch, roll float64, scaleX float32, scaleY float32) {
	// Sine and Cosine of Pitch and Roll
	sinP, cosP := float32(math.Sin(pitch)), float32(math.Cos(pitch))
	sinR, cosR := float32(math.Sin(roll)), float32(math.Cos(roll))
	// Calculate camera base vectors
	// Start from pure Yaw orientation mapped for OpenGL, and apply Pitch (up/down)
	// Forward vector (The direction the camera is looking)
	fX, fY, fZ := cosY*cosP, sinP, -sinY*cosP
	// Temporary Up vector (Tilted by Pitch, but without Roll)
	upX, upY, upZ := -cosY*sinP, cosP, sinY*sinP
	// Temporary Right vector (Always parallel to the floor before Roll)
	rightX, rightY, rightZ := sinY, float32(0), cosY
	// Apply Roll (Bobbing/Tilt), rotate Right and Up vectors around the Forward axis
	rX, rY, rZ := rightX*cosR+upX*sinR, rightY*cosR+upY*sinR, rightZ*cosR+upZ*sinR
	uX, uY, uZ := upX*cosR-rightX*sinR, upY*cosR-rightY*sinR, upZ*cosR-rightZ*sinR
	// View Matrix Translation (Inverse dot product) Note: positive because OpenGL looks toward -F
	tX, tY, tZ := -(rX*glX + rY*glY + rZ*glZ), -(uX*glX + uY*glY + uZ*glZ), fX*glX+fY*glY+fZ*glZ

	// Pure Projection Matrix (No Pitch Shearing)
	zFarRoom := m.roomZFar
	zNearRoom := m.roomZNear
	m.proj[0] = scaleX
	m.proj[1] = 0
	m.proj[2] = 0
	m.proj[3] = 0
	m.proj[4] = 0
	m.proj[5] = scaleY
	m.proj[6] = 0
	m.proj[7] = 0
	m.proj[8] = 0
	m.proj[9] = 0
	m.proj[10] = (zFarRoom + zNearRoom) / (zNearRoom - zFarRoom)
	m.proj[11] = -1
	m.proj[12] = 0
	m.proj[13] = 0
	m.proj[14] = (2 * zFarRoom * zNearRoom) / (zNearRoom - zFarRoom)
	m.proj[15] = 0

	// View Matrix (Standard OpenGL Column-Major Layout)
	m.view[0] = rX
	m.view[1] = uX
	m.view[2] = -fX
	m.view[3] = 0
	m.view[4] = rY
	m.view[5] = uY
	m.view[6] = -fY
	m.view[7] = 0
	m.view[8] = rZ
	m.view[9] = uZ
	m.view[10] = -fZ
	m.view[11] = 0
	m.view[12] = tX
	m.view[13] = tY
	m.view[14] = tZ
	m.view[15] = 1

	// Matrix inversion (Useful for dynamic Skyboxes or advanced Frustum Culling)
	//MatrixInverse4x4Ptr(&m.invView, &m.view)
	m0, m1, m2 := m.view[0], m.view[1], m.view[2]
	m4, m5, m6 := m.view[4], m.view[5], m.view[6]
	m8, m9, m10 := m.view[8], m.view[9], m.view[10]

	m.invView[0], m.invView[1], m.invView[2], m.invView[3] = m0, m4, m8, 0
	m.invView[4], m.invView[5], m.invView[6], m.invView[7] = m1, m5, m9, 0
	m.invView[8], m.invView[9], m.invView[10], m.invView[11] = m2, m6, m10, 0

	m.invView[12] = -(m0*tX + m1*tY + m2*tZ)
	m.invView[13] = -(m4*tX + m5*tY + m6*tZ)
	m.invView[14] = -(m8*tX + m9*tY + m10*tZ)
	m.invView[15] = 1
}

// updateRoomProj updates the room projection matrix based on orthographic size, near, and far room depth values.
func (m *Map) updateRoomProj(orthoSize, zNearRoom, zFarRoom float32) {
	diffZ := zFarRoom - zNearRoom
	m.roomProj[0] = 1.0 / orthoSize
	m.roomProj[1] = 0
	m.roomProj[2] = 0
	m.roomProj[3] = 0
	m.roomProj[4] = 0
	m.roomProj[5] = 1.0 / orthoSize
	m.roomProj[6] = 0
	m.roomProj[7] = 0
	m.roomProj[8] = 0
	m.roomProj[9] = 0
	m.roomProj[10] = -ndcRange / diffZ
	m.roomProj[11] = 0
	m.roomProj[12] = 0
	m.roomProj[13] = 0
	m.roomProj[14] = -(zFarRoom + zNearRoom) / diffZ
	m.roomProj[15] = 1

	for col := range 4 {
		for row := range 4 {
			sum := float32(0.0)
			for i := range 4 {
				sum += m.roomProj[i*4+row] * m.roomView[col*4+i]
			}
			m.roomSpace[col*4+row] = sum
		}
	}

	//MatrixMultiply4x4Ptr(m.roomSpacePtr, m.roomProjPtr, m.roomViewPtr)
}

// updateRoomView updates the transformation matrix for the room view based on the specified light camera position.
func (m *Map) updateRoomView(lX, lY, lZ float32) {
	const skew = 0.02
	m.roomView[0] = 1
	m.roomView[1] = 0
	m.roomView[2] = 0
	m.roomView[3] = 0
	m.roomView[4] = skew
	m.roomView[5] = skew
	m.roomView[6] = 1
	m.roomView[7] = 0
	m.roomView[8] = 0
	m.roomView[9] = -1
	m.roomView[10] = 0
	m.roomView[11] = 0
	m.roomView[12] = -lX
	m.roomView[13] = lY
	m.roomView[14] = -lZ
	m.roomView[15] = 1

	//inline matrix multiply
	for col := range 4 {
		for row := range 4 {
			sum := float32(0.0)
			for i := range 4 {
				sum += m.roomProj[i*4+row] * m.roomView[col*4+i]
			}
			m.roomSpace[col*4+row] = sum
		}
	}

	//MatrixMultiply4x4Ptr(m.roomSpacePtr, m.roomProjPtr, m.roomViewPtr)

	m.roomReady = true
}
