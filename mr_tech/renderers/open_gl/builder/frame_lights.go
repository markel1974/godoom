package builder

import (
	"unsafe"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/model/lights"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/api"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/metrics"
	"github.com/markel1974/godoom/mr_tech/textures"
)

//Omnidirezionali/CubeMaps

// ShadowLightNumber defines the maximum number of shadow-casting spotlights tracked per frame.
const ShadowLightNumber = 8

// SpotLightCandidate holds a scored spotlight considered for shadow allocation during a frame.
type SpotLightCandidate struct {
	id          uint64
	prevSlot    int
	distSq      float32
	stabScore   float32
	rawScore    float32
	posX        float32
	posY        float32
	posZ        float32
	lightType   float32
	colR        float32
	colG        float32
	colB        float32
	intensity   float32
	dirX        float32
	dirY        float32
	dirZ        float32
	falloff     float32
	cutOff      float32
	outerCutOff float32
}

func NewSpotLightCandidate() *SpotLightCandidate {
	return &SpotLightCandidate{}
}

// CandidateBetter reports whether a ranks ahead of b by score, previous slot stability, then ID.
func (a *SpotLightCandidate) CandidateBetter(b *SpotLightCandidate) bool {
	if a.stabScore != b.stabScore {
		return a.stabScore > b.stabScore
	}
	aPrev := a.prevSlot >= 0
	bPrev := b.prevSlot >= 0
	if aPrev != bPrev {
		return aPrev
	}
	if aPrev && bPrev && a.prevSlot != b.prevSlot {
		return a.prevSlot < b.prevSlot
	}
	return a.id < b.id
}

// FrameLights manages per-frame light data, including shadow selection and scene directional lighting state.
type FrameLights struct {
	ctx               api.IContext
	data              []float32
	dataPtr           unsafe.Pointer
	index             int
	freezeIndex       int
	stride            int32
	shadowLights      [ShadowLightNumber]*metrics.Light
	shadowLightsIndex int32
	prevShadowIDs     [ShadowLightNumber]uint64
	prevShadowCount   int
	spotCandidates    []*SpotLightCandidate
	spotCandidatesLen int
	shadowFinalized   bool
	useShadowLight    bool
	suppressDirForCSM bool
	hasSceneDir       bool
	sceneDirGL        [3]float32
	sceneColorInt     [4]float32
	debug             bool
}

// NewFrameLights creates a FrameLights buffer for up to maxLights and optionally enables shadow light tracking.
func NewFrameLights(ctx api.IContext, maxLights int, useShadowLight bool) *FrameLights {
	const stride = 16
	fl := &FrameLights{
		ctx:               ctx,
		data:              make([]float32, maxLights*stride),
		index:             0,
		freezeIndex:       0,
		shadowLightsIndex: 0,
		spotCandidates:    make([]*SpotLightCandidate, 64),
		spotCandidatesLen: 0,
		stride:            stride,
		useShadowLight:    useShadowLight,
	}
	if ctx != nil {
		fl.dataPtr = ctx.Ptr(fl.data)
	}
	for idx := range fl.shadowLights {
		fl.shadowLights[idx] = metrics.NewLight()
	}
	for idx := range fl.spotCandidates {
		fl.spotCandidates[idx] = NewSpotLightCandidate()
	}
	return fl
}

// DeepReset clears accumulated lights and shadow/spot bookkeeping, returning the frame to its initial index.
func (f *FrameLights) DeepReset() {
	f.freezeIndex = 0
	f.shadowLightsIndex = 0
	f.shadowFinalized = false
	f.spotCandidatesLen = 0
	f.Reset()
}

// Reset restores the light write index to the last frozen position.
func (f *FrameLights) Reset() {
	f.index = f.freezeIndex
}

// Freeze records the current light buffer index as the reset point.
func (f *FrameLights) Freeze() {
	f.freezeIndex = f.index
}

// LightsStride returns the size in bytes of one light entry in the lights buffer.
func (f *FrameLights) LightsStride() int32 {
	return f.stride * 4
}

// GetLights finalizes pending shadow data if needed and returns the light buffer pointer, size in bytes, and count.
func (f *FrameLights) GetLights() (unsafe.Pointer, int32, int32) {
	if !f.shadowFinalized {
		f.Finalize()
	}
	size := int32(f.index * 4)
	count := int32(f.index) / f.stride
	return f.dataPtr, size, count
}

// GetShadowLights returns the finalized shadow light slots and the number of active shadow lights.
func (f *FrameLights) GetShadowLights() ([ShadowLightNumber]*metrics.Light, int32) {
	if !f.shadowFinalized {
		f.Finalize()
	}
	return f.shadowLights, f.shadowLightsIndex
}

// SetSuppressDirectionalForCSM controls whether directional scene lights are omitted from the light buffer for CSM.
func (f *FrameLights) SetSuppressDirectionalForCSM(suppress bool) {
	f.suppressDirForCSM = suppress
}

// GetSceneDirectional returns the scene directional light direction, color/intensity, and whether one is set.
//func (f *FrameLights) GetSceneDirectional() ([3]float32, [4]float32, bool) {
//	return f.sceneDirGL, f.sceneColorInt, f.hasSceneDir
//}

// HasSceneDir reports whether a scene directional light is available for the current frame.
func (f *FrameLights) HasSceneDir() bool {
	return f.hasSceneDir
}

// GetSceneDir returns the scene directional light direction in GL coordinates.
func (f *FrameLights) GetSceneDir() (float32, float32, float32) {
	ptr := &f.sceneDirGL
	return ptr[0], ptr[1], ptr[2]
}

// GetSceneColorInt returns the scene directional light color components and intensity.
func (f *FrameLights) GetSceneColorInt() (float32, float32, float32, float32) {
	ptr := &f.sceneColorInt
	return ptr[0], ptr[1], ptr[2], ptr[3]
}

// Prepare resets per-frame shadow, spot candidate, and scene directional state before collecting lights.
func (f *FrameLights) Prepare() {
	f.shadowLightsIndex = 0
	f.shadowFinalized = false
	f.spotCandidatesLen = 0
	f.hasSceneDir = false
}

// Create adds the light to the frame buffer by kind, skipping negligible intensity and using spot distance/facing.
func (f *FrameLights) Create(light *lights.Light, distSq float64, isFront bool) {
	intensity := float32(light.GetIntensityStyled(textures.GlobalTick()))
	if intensity <= 0.001 {
		return
	}
	switch light.GetKind() {
	case config.LightKindOpenAir:
	case config.LightKindAmbient:
		f.doCreateAmbient(light, intensity)
	case config.LightKindDirectional:
		f.doCreateDirectional(light, intensity)
	case config.LightKindSpot:
		f.doCreateSpot(light, intensity, float32(distSq), isFront)
	case config.LightKindNone:
	default:
		f.doCreateDefault(light, intensity)
	}
}

// doCreateDefault adds a default light to the frame buffer, converting its position and direction to GL coordinates.
func (f *FrameLights) doCreateDefault(light *lights.Light, intensity float32) {
	r, g, b := light.GetRGB32()
	posX, posY, posZ := light.GetPosXYZ32()
	dirX, dirY, dirZ := light.GetDirXYZ32()
	f.doAdd(
		posX, posZ, -posY, float32(0),
		r, g, b, intensity,
		dirX, dirZ, -dirY, float32(light.GetFalloff()),
		float32(light.GetCutOff()), float32(light.GetOuterCutOff()),
	)
}

// doCreateAmbient appends an ambient light to the frame buffer using GL-space position and direction.
func (f *FrameLights) doCreateAmbient(light *lights.Light, intensity float32) {
	r, g, b := light.GetRGB32()
	posX, posY, posZ := light.GetPosXYZ32()
	dirX, dirY, dirZ := light.GetDirXYZ32()
	f.doAdd(
		posX, posZ, -posY, float32(3),
		r, g, b, intensity,
		dirX, dirZ, -dirY, float32(light.GetFalloff()),
		float32(light.GetCutOff()), float32(light.GetOuterCutOff()),
	)
}

// doCreateDirectional records the first scene directional light and adds it to the frame light buffer unless suppressed.
func (f *FrameLights) doCreateDirectional(light *lights.Light, intensity float32) {
	dirX, dirY, dirZ := light.GetDirXYZ32()
	r, g, b := light.GetRGB32()
	if !f.hasSceneDir {
		f.hasSceneDir = true
		f.sceneDirGL[0], f.sceneDirGL[1], f.sceneDirGL[2] = dirX, dirZ, -dirY
		f.sceneColorInt[0], f.sceneColorInt[1], f.sceneColorInt[2], f.sceneColorInt[3] = r, g, b, intensity
	}
	if f.suppressDirForCSM {
		return
	}
	posX, posY, posZ := light.GetPosXYZ32()
	f.doAdd(
		posX, posZ, -posY, float32(2),
		r, g, b, intensity,
		dirX, dirZ, -dirY, float32(light.GetFalloff()),
		float32(light.GetCutOff()), float32(light.GetOuterCutOff()),
	)
}

// doCreateSpot adds a spot light to the frame, using a shadow light slot when enabled and available.
// It converts position and direction to GL coordinates before storing non-shadow spot light data.
func (f *FrameLights) doCreateSpot(light *lights.Light, intensity float32, distSq float32, isFront bool) {
	added := false
	if f.useShadowLight {
		added = f.tryAddShadowLight(light, intensity, distSq, isFront)
	}
	if !added {
		posX, posY, posZ := light.GetPosXYZ32()
		r, g, b := light.GetRGB32()
		dirX, dirY, dirZ := light.GetDirXYZ32()
		f.doAdd(
			posX, posZ, -posY, float32(1),
			r, g, b, intensity,
			dirX, dirZ, -dirY, float32(light.GetFalloff()),
			float32(light.GetCutOff()), float32(light.GetOuterCutOff()),
		)
	}
}

// doAdd appends one light record to the frame buffer, growing storage when needed.
func (f *FrameLights) doAdd(posX, posY, posZ, lightType float32, colR, colG, colB, intensity float32, dirX, dirY, dirZ, falloff float32, cutOff, outerCutOff float32) {
	idx := f.index
	if idx+int(f.stride) > len(f.data) {
		f.grow()
	}
	f.index += int(f.stride)

	f.data[idx] = posX
	f.data[idx+1] = posY
	f.data[idx+2] = posZ
	f.data[idx+3] = lightType
	f.data[idx+4] = colR
	f.data[idx+5] = colG
	f.data[idx+6] = colB
	f.data[idx+7] = intensity
	f.data[idx+8] = dirX
	f.data[idx+9] = dirY
	f.data[idx+10] = dirZ
	f.data[idx+11] = falloff
	f.data[idx+12] = cutOff
	f.data[idx+13] = outerCutOff
	f.data[idx+14] = 0
	f.data[idx+15] = 0
}

// tryAddShadowLight evaluates a spotlight for shadow casting and records it as a candidate when eligible.
// It returns true if the light is accepted for shadow consideration.
func (f *FrameLights) tryAddShadowLight(light *lights.Light, intensity float32, distSq float32, isFront bool) bool {
	id := light.GetId()
	prevSlot := f.prevSlotOf(id)
	falloff := float32(light.GetFalloff())
	radius := float32(light.GetRadius())
	unStyledIntensity := float32(light.GetIntensity())

	attInt := unStyledIntensity
	if intensity > attInt {
		attInt = intensity
	}
	if attInt < 0.1 {
		attInt = 0.1
	}
	attFall := falloff
	if attFall < 1.0 {
		attFall = 1.0
	}
	effRadius := float32(4.605) * attFall * attInt

	enterRange := effRadius * 3.0
	if radius*3.0 > enterRange {
		enterRange = radius * 3.0
	}
	if enterRange < 2048.0 {
		enterRange = 2048.0
	}
	if prevSlot >= 0 {
		enterRange *= 1.25
	}
	maxDistSq := enterRange * enterRange

	nearRadius := effRadius + 300.0
	if prevSlot >= 0 {
		nearRadius = effRadius + 420.0
	}
	nearDistSq := nearRadius * nearRadius

	if distSq > maxDistSq || (!isFront && distSq > nearDistSq) {
		return false
	}

	kneeSq := effRadius*effRadius*0.25 + 1.0
	rawScore := (attInt * effRadius) / (distSq + kneeSq)
	stabScore := rawScore
	if prevSlot >= 0 {
		// Strong incumbent hysteresis (~4x score / ~2x distance) keeps active shadowed spotlights
		// anchored in their atlas slots as the player moves and turns.
		stabScore *= 4.0
	} else if !isFront {
		stabScore *= 0.5
	}

	if f.spotCandidatesLen >= len(f.spotCandidates) {
		oldLen := len(f.spotCandidates)
		newLen := oldLen + 2
		newSpotCandidates := make([]*SpotLightCandidate, newLen)
		copy(newSpotCandidates, f.spotCandidates)
		f.spotCandidates = newSpotCandidates
		for idx := oldLen; idx < newLen; idx++ {
			f.spotCandidates[idx] = NewSpotLightCandidate()
		}
	}

	ptr := f.spotCandidates[f.spotCandidatesLen]
	ptr.lightType = float32(1)
	posX, posY, posZ := light.GetPosXYZ32()
	dirX, dirY, dirZ := light.GetDirXYZ32()
	ptr.id = id
	ptr.prevSlot = prevSlot
	ptr.distSq = distSq
	ptr.stabScore = stabScore
	ptr.rawScore = rawScore
	ptr.posX, ptr.posY, ptr.posZ = posX, posZ, -posY
	ptr.colR, ptr.colG, ptr.colB = light.GetRGB32()
	ptr.dirX, ptr.dirY, ptr.dirZ = dirX, dirZ, -dirY
	ptr.intensity = intensity
	ptr.falloff = falloff
	ptr.cutOff = float32(light.GetOuterCutOff())
	ptr.outerCutOff = float32(light.GetOuterCutOff())
	f.spotCandidatesLen++

	return true
}

// Finalize selects and assigns shadow-casting spot lights for the frame, preserving slots when possible.
// Finalize moves non-selected candidates to the regular light list and ignores repeated calls.
func (f *FrameLights) Finalize() {
	if f.shadowFinalized {
		return
	}
	f.shadowFinalized = true

	n := f.spotCandidatesLen
	if n == 0 {
		f.shadowLightsIndex = 0
		f.prevShadowCount = 0
		clear(f.prevShadowIDs[:])
		return
	}

	winnerCount := n
	if winnerCount > ShadowLightNumber {
		winnerCount = ShadowLightNumber
	}

	for i := 0; i < winnerCount; i++ {
		best := i
		for j := i + 1; j < n; j++ {
			if f.spotCandidates[j].CandidateBetter(f.spotCandidates[best]) {
				best = j
			}
		}
		if best != i {
			f.spotCandidates[i] = f.spotCandidates[best]
			f.spotCandidates[best] = f.spotCandidates[i]
		}
	}

	for i := winnerCount; i < n; i++ {
		c := f.spotCandidates[i]
		f.doAdd(
			c.posX, c.posY, c.posZ, c.lightType,
			c.colR, c.colG, c.colB, c.intensity,
			c.dirX, c.dirY, c.dirZ, c.falloff,
			c.cutOff, c.outerCutOff,
		)
	}

	var slotUsed [ShadowLightNumber]bool
	var assigned [ShadowLightNumber]int
	for i := 0; i < winnerCount; i++ {
		assigned[i] = -1
		slot := f.spotCandidates[i].prevSlot
		if slot >= 0 && slot < winnerCount && !slotUsed[slot] {
			slotUsed[slot] = true
			assigned[i] = slot
		}
	}

	nextFree := 0
	for i := 0; i < winnerCount; i++ {
		if assigned[i] >= 0 {
			continue
		}
		for slotUsed[nextFree] {
			nextFree++
		}
		slotUsed[nextFree] = true
		assigned[i] = nextFree
	}

	f.shadowLightsIndex = int32(winnerCount)
	f.prevShadowCount = winnerCount
	clear(f.prevShadowIDs[:])
	for i := 0; i < winnerCount; i++ {
		ptr := f.spotCandidates[i]
		slot := assigned[i]
		f.shadowLights[slot].Assign(
			ptr.posX, ptr.posY, ptr.posZ, ptr.lightType,
			ptr.colR, ptr.colG, ptr.colB, ptr.intensity,
			ptr.dirX, ptr.dirY, ptr.dirZ, ptr.falloff,
			ptr.cutOff, ptr.outerCutOff, ptr.rawScore,
		)
		f.prevShadowIDs[slot] = ptr.id
	}
}

// prevSlotOf returns the previous shadow slot index for id, or -1 if id is not present.
func (f *FrameLights) prevSlotOf(id uint64) int {
	for i := 0; i < f.prevShadowCount; i++ {
		if f.prevShadowIDs[i] == id {
			return i
		}
	}
	return -1
}

// grow expands the light data buffer, preserving existing values and refreshing the context pointer if available.
func (f *FrameLights) grow() {
	newSize := len(f.data) * 2
	if newSize == 0 {
		newSize = 128 * int(f.stride)
	}
	newData := make([]float32, newSize)
	copy(newData, f.data)
	f.data = newData
	if f.ctx != nil {
		f.dataPtr = f.ctx.Ptr(f.data)
	}
}
