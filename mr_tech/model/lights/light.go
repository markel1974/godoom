package lights

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

const defaultFalloff = 10.0

type IParent interface {
}

// Light represents a light source with an intensity, falloff, type, and position in 3D space.
type Light struct {
	id               uint64
	parent           IParent
	intensity        float64
	intensityDefault float64
	falloff          float64
	kind             config.LightKind
	pos              geometry.XYZ
	aabb             *aabb.AABB
	r                float64
	g                float64
	b                float64
	dirX             float64
	dirY             float64
	dirZ             float64
	cutOff           float64
	outerCutOff      float64
	style            []float64
	radius           float64
}

// NewLight creates and returns a new Light instance with default values for intensity, falloff, and stage.
func NewLight() *Light {
	l := &Light{
		id:               uint64(rigid_body.GetGlobalId()),
		parent:           nil,
		intensity:        0.0,
		intensityDefault: 0.0,
		falloff:          defaultFalloff,
		kind:             config.LightKindNone,
		aabb:             aabb.NewAABB(),
		r:                1.0,
		g:                1.0,
		b:                1.0,
		radius:           0.0,
	}
	return l
}

// Setup configures the Light object by setting its intensity, falloff, stage, and position. Normalizes intensity between 0.0 and 1.0.
func (cl *Light) Setup(c *config.Light, coords geometry.XYZ) {
	cl.r = c.R
	cl.g = c.G
	cl.b = c.B
	cl.dirX = c.DirX
	cl.dirY = c.DirY
	cl.dirZ = c.DirZ
	cl.intensity = c.Intensity
	cl.falloff = c.Falloff
	cl.style = c.Style
	cl.pos = geometry.XYZ{X: coords.X, Y: coords.Y, Z: coords.Z}
	cl.kind = c.Kind
	cl.cutOff = math.Cos(c.CutOff * math.Pi / 180.0)
	cl.outerCutOff = math.Cos(c.OuterCutOff * math.Pi / 180.0)
	// Raggio di influenza massimo reale (stessa formula di decadimento esponenziale dello shader GLSL: e^-4.605 ≈ 0.01)
	influence := 4.605
	if c.Intensity > 1.0 {
		influence *= c.Intensity
	}
	cl.radius = c.Falloff * influence
	if cl.radius < 100.0 {
		cl.radius = 100.0
	}

	if len(cl.style) == 0 {
		cl.style = []float64{1.0}
	}
	if len(cl.style) == 1 {
		cl.intensityDefault = cl.GetFrame(0)
	}

	switch cl.kind {
	case config.LightKindAmbient:
		//nothing to do
	case config.LightKindOpenAir:
		cl.pos.Z = math.Abs(cl.pos.Z) * 1000
	case config.LightKindSpot:
		//nothing to do
	default:
		//TODO Complete with all kinds of light
	}

	cl.Rebuild()
}

// Rebuild recalculates the AABB of the light based on its position and real falloff radius.
func (cl *Light) Rebuild() {
	r := cl.radius
	cl.aabb.Rebuild(cl.pos.X-r, cl.pos.Y-r, cl.pos.Z-r, cl.pos.X+r, cl.pos.Y+r, cl.pos.Z+r)
}

// GetId returns the unique identifier of the Light.
func (cl *Light) GetId() uint64 {
	return cl.id
}

// SetParent assigns a parent Volume to the Light, establishing a hierarchical relationship.
func (cl *Light) SetParent(p IParent) {
	cl.parent = p
}

// GetParent retrieves the location associated with the Light instance
func (cl *Light) GetParent() IParent {
	return cl.parent
}

// GetAABB retrieves the axis-aligned bounding box (AABB) associated with the Light object. Returns a pointer to AABB.
func (cl *Light) GetAABB() *aabb.AABB {
	return cl.aabb
}

// GetKind retrieves the type of the light as a LightKind value.
func (cl *Light) GetKind() config.LightKind {
	return cl.kind
}

// GetIntensity returns the current intensity of the light as a float64 value normalized between 0.0 and 1.0.
func (cl *Light) GetIntensity() float64 {
	return cl.intensity
}

// GetIntensityStyled calculates the styled intensity of the light at
func (cl *Light) GetIntensityStyled(tick uint64) float64 {
	const groupSize = 6.0
	if cl.intensityDefault > 0 {
		return cl.intensityDefault
	}
	frameFloat := float64(tick) / groupSize //textures.TickGrouped(tick, int(groupSize))
	return cl.GetFrame(frameFloat)
}

// GetFalloff returns the attenuation distance (radius of influence) of the light.
func (cl *Light) GetFalloff() float64 {
	return cl.falloff
}

// GetPos retrieves the position of the light in 3D space as a geometry.XYZ value.
func (cl *Light) GetPos() geometry.XYZ {
	return cl.pos
}

// GetPosXYZ retrieves the X, Y, and Z coordinates of the light's position as separate float64 values.
func (cl *Light) GetPosXYZ() (float64, float64, float64) {
	return cl.pos.X, cl.pos.Y, cl.pos.Z
}

func (cl *Light) GetPosXYZ32() (float32, float32, float32) {
	return float32(cl.pos.X), float32(cl.pos.Y), float32(cl.pos.Z)
}

// GetDistSq returns the squared distance from the light's position to the given 3D point.
func (cl *Light) GetDistSq(pX, pY, pZ float64) float64 {
	dx := cl.pos.X - pX
	dy := cl.pos.Y - pY
	dz := cl.pos.Z - pZ
	distSq := dx*dx + dy*dy + dz*dz
	return distSq
}

// GetRed returns the red color component of the light.
func (cl *Light) GetRed() float64 {
	return cl.r
}

// GetGreen returns the green color component of the light.
func (cl *Light) GetGreen() float64 {
	return cl.g
}

// GetBlue returns the blue color component of the light.
func (cl *Light) GetBlue() float64 {
	return cl.b
}

// GetRGB returns the RGB color components of the light as three float64 values.
func (cl *Light) GetRGB() (float64, float64, float64) {
	return cl.r, cl.g, cl.b
}

// GetRGB32 returns the light's RGB color components as float32 values.
func (cl *Light) GetRGB32() (float32, float32, float32) {
	return float32(cl.r), float32(cl.g), float32(cl.b)
}

// GetDirX returns the X component of the light's direction vector.
func (cl *Light) GetDirX() float64 {
	return cl.dirX
}

// GetDirY returns the Y component of the light's direction vector.
func (cl *Light) GetDirY() float64 {
	return cl.dirY
}

// GetDirZ returns the Z component of the light's direction vector.
func (cl *Light) GetDirZ() float64 {
	return cl.dirZ
}

// GetDirXYZ retrieves the X, Y, and Z components of the light's direction vector as separate float64 values.
func (cl *Light) GetDirXYZ() (float64, float64, float64) {
	return cl.dirX, cl.dirY, cl.dirZ
}

// GetDirXYZ32 returns the light direction vector components as float32 values.
func (cl *Light) GetDirXYZ32() (float32, float32, float32) {
	return float32(cl.dirX), float32(cl.dirY), float32(cl.dirZ)
}

// GetCutOff returns the inner cutoff angle (in cosine) for spotlight calculations.
func (cl *Light) GetCutOff() float64 {
	return cl.cutOff
}

// GetOuterCutOff returns the outer cutoff angle (in cosine) for spotlight calculations.
func (cl *Light) GetOuterCutOff() float64 {
	return cl.outerCutOff
}

// GetFrame calculates the intensity of the light at a given frame index based on its style and current intensity.
func (cl *Light) GetFrame(frameFloat float64) float64 {
	idx := int(frameFloat) % len(cl.style)
	return cl.intensity * cl.style[idx]
}

// GetRadius retrieves the effective radius of influence for the light, determined by its falloff and configuration.
func (cl *Light) GetRadius() float64 {
	return cl.radius
}
