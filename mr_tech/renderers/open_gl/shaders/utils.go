package shaders

import (
	"fmt"
	"strings"

	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/api"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/metrics"
)

// IAssets provides access to asset data by virtual path.
type IAssets interface {
	BasePath(vPath string) string

	Read(p string) ([]byte, error)

	ReadMulti(a string, b string) ([]byte, []byte, error)
}

// ShaderCompile creates and compiles a shader from source, returning its handle or a compile error with the info log.
func ShaderCompile(ctx api.IContext, id string, source string, shaderType uint32) (uint32, error) {
	shader := ctx.CreateShader(shaderType)
	cSources, free := ctx.Strs(source + "\x00")
	ctx.ShaderSource(shader, 1, cSources, nil)
	free()
	ctx.CompileShader(shader)

	var status int32
	ctx.GetShaderiv(shader, api.COMPILE_STATUS, &status)
	if status == api.FALSE {
		var logLength int32
		ctx.GetShaderiv(shader, api.INFO_LOG_LENGTH, &logLength)
		log := strings.Repeat("\x00", int(logLength+1))
		ctx.GetShaderInfoLog(shader, logLength, nil, ctx.Str(log))
		return 0, fmt.Errorf("failed to compile shader %s: %v", id, log)
	}
	return shader, nil
}

// ShaderCreateProgram links vertex and fragment shaders into a program, makes it current, and deletes the shaders.
// ShaderCreateProgram returns the program ID, or an error if linking fails.
func ShaderCreateProgram(ctx api.IContext, id string, vertexShader uint32, fragmentShader uint32) (uint32, error) {
	//fmt.Printf(
	//	"ShaderCreateProgram: id=%s vertexShader=%d fragmentShader=%d\n",
	//	id,
	//	vertexShader,
	//	fragmentShader,
	//)

	shaderProgram := ctx.CreateProgram()
	ctx.AttachShader(shaderProgram, vertexShader)
	ctx.AttachShader(shaderProgram, fragmentShader)
	ctx.LinkProgram(shaderProgram)
	var status int32
	ctx.GetProgramiv(shaderProgram, api.LINK_STATUS, &status)
	if status == api.FALSE {
		return 0, fmt.Errorf("failed to link shader prg: %s", id)
	}
	ctx.UseProgram(shaderProgram)
	ctx.DeleteShader(fragmentShader)
	ctx.DeleteShader(vertexShader)

	return shaderProgram, nil
}

// FogUniformLocs caches shader uniform locations for binding atmosphere fog state.
type FogUniformLocs struct {
	ctx          api.IContext
	enabled      int32
	color        int32
	sunColor     int32
	params       int32
	heightParams int32
}

// NewFogUniformLocs creates fog uniform location bindings for the given shader program.
func NewFogUniformLocs(ctx api.IContext, prg uint32) *FogUniformLocs {
	return &FogUniformLocs{
		ctx:          ctx,
		enabled:      ctx.GetUniformLocation(prg, ctx.Str("u_fogEnabled\x00")),
		color:        ctx.GetUniformLocation(prg, ctx.Str("u_fogColor\x00")),
		sunColor:     ctx.GetUniformLocation(prg, ctx.Str("u_fogSunColor\x00")),
		params:       ctx.GetUniformLocation(prg, ctx.Str("u_fogParams\x00")),
		heightParams: ctx.GetUniformLocation(prg, ctx.Str("u_fogHeightParams\x00")),
	}
}

// BindAtmosphereFog binds atmosphere fog enabled state and shader parameters to cached uniforms.
func (locs *FogUniformLocs) BindAtmosphereFog(fog *metrics.AtmosphereFog) {
	if fog != nil && fog.IsEnabled() {
		locs.ctx.Uniform1i(locs.enabled, 1)
		locs.BindValues(fog)
	} else {
		if locs.enabled >= 0 {
			locs.ctx.Uniform1i(locs.enabled, 0)
		}
	}
}

// BindValues binds fog color, sun color, parameter, and height uniforms when their locations are valid.
func (locs *FogUniformLocs) BindValues(fog *metrics.AtmosphereFog) {
	if locs.color >= 0 {
		r, g, b, _ := fog.GetColor()
		locs.ctx.Uniform3f(locs.color, r, g, b)
	}
	if locs.sunColor >= 0 {
		r, g, b, _ := fog.GetSunColor()
		locs.ctx.Uniform3f(locs.sunColor, r, g, b)
	}
	if locs.params >= 0 {
		start, invRange, density, sunScatter := fog.GetOptions()
		locs.ctx.Uniform4f(locs.params, start, invRange, density, sunScatter)
	}
	if locs.heightParams >= 0 {
		heightBase, heightFalloff, zFar, _ := fog.GetSize()
		locs.ctx.Uniform3f(locs.heightParams, heightBase, heightFalloff, zFar)
	}
}
