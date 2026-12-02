package metrics

import "github.com/markel1974/godoom/mr_tech/model"

// AtmosphereFog stores horizon fog settings for atmospheric rendering.
// It controls fog color, sun scattering, range, density, and height-based attenuation.
type AtmosphereFog struct {
	enabled       bool
	color         [4]float32
	sunColor      [4]float32
	start         float32
	end           float32
	autoStart     bool
	autoEnd       bool
	density       float32
	heightBase    float32
	heightFalloff float32
	sunScatter    float32
	zFar          float32
	invRange      float32
	colorPtr      *float32
	sunColorPtr   *float32
}

// NewAtmosphereFog creates an AtmosphereFog with default colors, density, scattering, and automatic range.
// It initializes internal color pointers for shader parameter access.
func NewAtmosphereFog() *AtmosphereFog {
	fog := &AtmosphereFog{
		color:      [4]float32{0.68, 0.78, 0.90, 0.0},
		sunColor:   [4]float32{1.20, 1.02, 0.78, 0.0},
		autoStart:  true,
		autoEnd:    true,
		density:    1.0,
		sunScatter: 0.45,
		zFar:       4096.0,
	}
	fog.colorPtr = &fog.color[0]
	fog.sunColorPtr = &fog.sunColor[0]
	return fog
}

// ConfigureFromCalibration applies fog settings from cal, using defaults for invalid ranges and ignoring nil input.
func (f *AtmosphereFog) ConfigureFromCalibration(cal *model.Calibration) {
	if cal == nil {
		return
	}
	f.enabled = cal.EnableHorizonFog
	if cal.FogColor[0] > 0 || cal.FogColor[1] > 0 || cal.FogColor[2] > 0 {
		f.color[0], f.color[1], f.color[2], f.color[3] = float32(cal.FogColor[0]), float32(cal.FogColor[1]), float32(cal.FogColor[2]), 0.0
	}
	if cal.FogSunColor[0] > 0 || cal.FogSunColor[1] > 0 || cal.FogSunColor[2] > 0 {
		f.sunColor[0], f.sunColor[1], f.sunColor[2], f.sunColor[3] = float32(cal.FogSunColor[0]), float32(cal.FogSunColor[1]), float32(cal.FogSunColor[2]), 0.0
	}
	f.autoStart = cal.FogStart <= 0
	f.autoEnd = cal.FogEnd <= 0
	if !f.autoStart {
		f.start = float32(cal.FogStart)
	}
	if !f.autoEnd {
		f.end = float32(cal.FogEnd)
	}
	if cal.FogDensity > 0 {
		f.density = float32(cal.FogDensity)
	} else {
		f.density = 1.0
	}
	f.heightBase = float32(cal.FogHeightBase)
	if cal.FogHeightFalloff > 0 {
		f.heightFalloff = float32(cal.FogHeightFalloff)
	} else {
		f.heightFalloff = 0
	}
	if cal.FogSunScatter < 0 {
		f.sunScatter = 0
	} else if cal.FogSunScatter > 1 {
		f.sunScatter = 1
	} else {
		f.sunScatter = float32(cal.FogSunScatter)
	}
	zFar := float32(4096.0)
	if cal.ZFar > 0 {
		zFar = float32(cal.ZFar)
	}
	f.Update(zFar)
}

// SetEnabled toggles whether atmospheric fog is active.
func (f *AtmosphereFog) SetEnabled(enabled bool) {
	f.enabled = enabled
}

// IsEnabled reports whether atmosphere fog is enabled.
func (f *AtmosphereFog) IsEnabled() bool {
	return f.enabled
}

// SetColors sets the fog and sun-scattering RGB colors, resetting alpha components to zero.
func (f *AtmosphereFog) SetColors(fogR, fogG, fogB, sunR, sunG, sunB float32) {
	f.color[0], f.color[1], f.color[2], f.color[3] = fogR, fogG, fogB, 0.0
	f.sunColor[0], f.sunColor[1], f.sunColor[2], f.sunColor[3] = sunR, sunG, sunB, 0.0
}

// SetRange sets fog distance bounds, density, and sun scattering.
// Nonpositive start or end values enable automatic bounds based on the current far plane.
// Positive density values replace the current density, and sun scattering is clamped to [0, 1].
func (f *AtmosphereFog) SetRange(start, end, density, sunScatter float32) {
	f.autoStart = start <= 0
	f.autoEnd = end <= 0
	if !f.autoStart {
		f.start = start
	}
	if !f.autoEnd {
		f.end = end
	}
	if density > 0 {
		f.density = density
	}
	if sunScatter < 0 {
		sunScatter = 0
	} else if sunScatter > 1 {
		sunScatter = 1
	}
	f.sunScatter = sunScatter
	f.Update(f.zFar)
}

// SetHeightParams sets the fog height base and vertical falloff.
// Negative falloff values are clamped to zero.
func (f *AtmosphereFog) SetHeightParams(baseHeight, falloff float32) {
	f.heightBase = baseHeight
	if falloff < 0 {
		falloff = 0
	}
	f.heightFalloff = falloff
}

// Update sets the fog far plane, defaults invalid small values, and refreshes automatic fog range bounds.
func (f *AtmosphereFog) Update(zFar float32) {
	f.updateZFar(zFar)
	f.updateInvRange()
}

// GetColor returns the fog color components as red, green, blue, and alpha values.
func (f *AtmosphereFog) GetColor() (float32, float32, float32, float32) {
	return f.color[0], f.color[1], f.color[2], f.color[3]
}

// GetSunColor returns the sun scattering color components as red, green, blue, and alpha.
func (f *AtmosphereFog) GetSunColor() (float32, float32, float32, float32) {
	return f.sunColor[0], f.sunColor[1], f.sunColor[2], f.sunColor[3]
}

// GetInvRange returns the cached inverse fog range used to scale fog interpolation.
func (f *AtmosphereFog) GetInvRange() float32 {
	return f.invRange
}

// GetOptions returns fog start distance, inverse range, density, and sun scatter factor.
func (f *AtmosphereFog) GetOptions() (float32, float32, float32, float32) {
	return f.start, f.GetInvRange(), f.density, f.sunScatter
}

// GetSize returns height base, height falloff, far clipping distance, and a zero padding value.
func (f *AtmosphereFog) GetSize() (float32, float32, float32, float32) {
	return f.heightBase, f.heightFalloff, f.zFar, 0.0
}

// GetShaderParams returns packed fog color, sun color, range, density, scattering, and height values for shaders.
// fogParams contains start, inverse range, density, and sun scatter; heightParams contains base, falloff, zFar, and zero.
func (f *AtmosphereFog) GetShaderParams() (color, sunColor, fogParams, heightParams [4]float32) {
	return f.color, f.sunColor, [4]float32{f.start, f.invRange, f.density, f.sunScatter}, [4]float32{f.heightBase, f.heightFalloff, f.zFar, 0.0}
}

// updateZFar sets the far plane, defaults too-small values, and refreshes automatic fog range bounds.
func (f *AtmosphereFog) updateZFar(zFar float32) {
	if zFar <= 16.0 {
		zFar = 4096.0
	}
	f.zFar = zFar
	if f.autoEnd {
		f.end = zFar * 0.95
	}
	if f.autoStart {
		f.start = f.end * 0.25
	}
	if f.end <= f.start+1.0 {
		f.end = f.start + 1.0
	}
}

// updateInvRange recalculates the inverse fog range from the current start and end distances.
// It uses 1.0 when the range span is too small to safely invert.
func (f *AtmosphereFog) updateInvRange() {
	f.invRange = 1.0
	if span := f.end - f.start; span > 1.0 {
		f.invRange = 1.0 / span
	}
}
