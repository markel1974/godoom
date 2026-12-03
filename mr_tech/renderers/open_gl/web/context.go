//go:build js && wasm

package web

import (
	"fmt"
	"strings"
	"sync"
	"syscall/js"
	"unsafe"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/api"
)

const (
	glNone             = uint32(0)
	glColorAttachment0 = uint32(0x8CE0)
)

const fnMultiDrawElements = `
(function() {
    var ext = null;
    var checked = false;
    return function(gl, mode, counts, type, offsets, drawcount) {
        if (!checked) {
            ext = gl.getExtension('WEBGL_multi_draw');
            checked = true;
        }
        if (ext) {
            ext.multiDrawElementsWEBGL(mode, counts, 0, type, offsets, 0, drawcount);
            return;
        }
        for (let i = 0; i < drawcount; ++i) {
            gl.drawElements(mode, counts[i], type, offsets[i]);
        }
    };
})()
`

// Context represents a WebGL rendering context, managing WebGL resources and interactions with the underlying JS environment.
type Context struct {
	win *Window
	cfg WindowConfig
	gl  js.Value

	buffers  ResourceTracker
	textures ResourceTracker
	programs ResourceTracker
	shaders  ResourceTracker
	vaos     ResourceTracker
	fbos     ResourceTracker
	rbos     ResourceTracker
	queries  ResourceTracker

	currentProgram uint32

	uniforms []js.Value

	ptrMap   map[uintptr]interface{}
	ptrMutex sync.Mutex

	scratch                           jsScratchBuffer
	scratchAux                        jsScratchBuffer
	scratchMatrixBuffer               js.Value
	scratchMatrixBytes                js.Value
	scratch3fvBuffer                  js.Value
	scratch3fvBytes                   js.Value
	scratchOffsets                    []uint32
	fn_activeTexture                  js.Value
	fn_attachShader                   js.Value
	fn_bindBuffer                     js.Value
	fn_bindBufferBase                 js.Value
	fn_bindFramebuffer                js.Value
	fn_bindRenderbuffer               js.Value
	fn_bindTexture                    js.Value
	fn_bindVertexArray                js.Value
	fn_blendEquation                  js.Value
	fn_blendFunc                      js.Value
	fn_blitFramebuffer                js.Value
	fn_bufferData                     js.Value
	fn_bufferSubData                  js.Value
	fn_checkFramebufferStatus         js.Value
	fn_clear                          js.Value
	fn_colorMask                      js.Value
	fn_clearColor                     js.Value
	fn_compileShader                  js.Value
	fn_createBuffer                   js.Value
	fn_createFramebuffer              js.Value
	fn_createProgram                  js.Value
	fn_createRenderbuffer             js.Value
	fn_createShader                   js.Value
	fn_createQuery                    js.Value
	fn_deleteQuery                    js.Value
	fn_beginQuery                     js.Value
	fn_endQuery                       js.Value
	fn_getQueryParameter              js.Value
	fn_createTexture                  js.Value
	fn_createVertexArray              js.Value
	fn_deleteBuffer                   js.Value
	fn_deleteFramebuffer              js.Value
	fn_deleteRenderbuffer             js.Value
	fn_deleteShader                   js.Value
	fn_deleteTexture                  js.Value
	fn_deleteVertexArray              js.Value
	fn_depthFunc                      js.Value
	fn_depthMask                      js.Value
	fn_disable                        js.Value
	fn_drawArrays                     js.Value
	fn_drawBuffers                    js.Value
	fn_drawElements                   js.Value
	fn_drawElementsInstanced          js.Value
	fn_cullFace                       js.Value
	fn_multiDrawElements              js.Value
	fn_enable                         js.Value
	fn_enableVertexAttribArray        js.Value
	fn_framebufferRenderbuffer        js.Value
	fn_framebufferTexture2D           js.Value
	fn_framebufferTextureLayer        js.Value
	fn_copyTexSubImage3D              js.Value
	fn_generateMipmap                 js.Value
	fn_getExtension                   js.Value
	fn_getParameter                   js.Value
	fn_getProgramInfoLog              js.Value
	fn_getProgramParameter            js.Value
	fn_getShaderInfoLog               js.Value
	fn_getShaderParameter             js.Value
	fn_getUniformBlockIndex           js.Value
	fn_getUniformLocation             js.Value
	fn_linkProgram                    js.Value
	fn_polygonOffset                  js.Value
	fn_readBuffer                     js.Value
	fn_renderbufferStorage            js.Value
	fn_renderbufferStorageMultisample js.Value
	fn_scissor                        js.Value
	fn_shaderSource                   js.Value
	fn_texImage2D                     js.Value
	fn_texImage3D                     js.Value
	fn_texParameterf                  js.Value
	fn_texParameteri                  js.Value
	fn_texSubImage2D                  js.Value
	fn_texSubImage3D                  js.Value
	fn_uniform1f                      js.Value
	fn_uniform1i                      js.Value
	fn_uniform1iv                     js.Value
	fn_uniform2f                      js.Value
	fn_uniform3f                      js.Value
	fn_uniform3fv                     js.Value
	fn_uniform4f                      js.Value
	fn_uniformBlockBinding            js.Value
	fn_uniformMatrix4fv               js.Value
	fn_useProgram                     js.Value
	fn_vertexAttribDivisor            js.Value
	fn_vertexAttribPointer            js.Value
	fn_viewport                       js.Value
	jsArrayBuffer                     js.Value
	jsInt8Array                       js.Value
	jsUint8Array                      js.Value
	jsInt16Array                      js.Value
	jsUint16Array                     js.Value
	jsInt32Array                      js.Value
	jsUint32Array                     js.Value
	jsFloat32Array                    js.Value
	jsConsole                         js.Value
}

// jsScratchBuffer owns a JavaScript heap ArrayBuffer and typed array views over it.
// Using JS-owned memory instead of direct views over wasm.memory.buffer guarantees
// WebGL/typed views are never detached or shrunk to 0 bytes by Go memory.grow().
type jsScratchBuffer struct {
	buf     js.Value
	u8      js.Value
	i8      js.Value
	i16     js.Value
	u16     js.Value
	i32     js.Value
	u32     js.Value
	f32     js.Value
	byteCap int
}

// NewContextWeb initializes and returns a new WebGL rendering context for the provided JavaScript WebGL context.
func NewContext(width int, height int, fps int, player *config.Player, vsync bool) *Context {
	cfg := WindowConfig{
		Width:  width,
		Height: height,
		Fps:    fps,
		VSync:  vsync,
	}
	ctx := &Context{
		cfg:      cfg,
		buffers:  NewResourceTracker(),
		textures: NewResourceTracker(),
		programs: NewResourceTracker(),
		shaders:  NewResourceTracker(),
		vaos:     NewResourceTracker(),
		fbos:     NewResourceTracker(),
		rbos:     NewResourceTracker(),
		queries:  NewResourceTracker(),
		uniforms: []js.Value{js.Null()},
		ptrMap:   make(map[uintptr]interface{}),
	}

	ctx.initJSTypes()
	ctx.win = NewGLWindow(ctx, cfg, player)
	ctx.fn_activeTexture = ctx.gl.Get("activeTexture").Call("bind", ctx.gl)
	ctx.fn_attachShader = ctx.gl.Get("attachShader").Call("bind", ctx.gl)
	ctx.fn_bindBuffer = ctx.gl.Get("bindBuffer").Call("bind", ctx.gl)
	ctx.fn_bindBufferBase = ctx.gl.Get("bindBufferBase").Call("bind", ctx.gl)
	ctx.fn_bindFramebuffer = ctx.gl.Get("bindFramebuffer").Call("bind", ctx.gl)
	ctx.fn_bindRenderbuffer = ctx.gl.Get("bindRenderbuffer").Call("bind", ctx.gl)
	ctx.fn_bindTexture = ctx.gl.Get("bindTexture").Call("bind", ctx.gl)
	ctx.fn_bindVertexArray = ctx.gl.Get("bindVertexArray").Call("bind", ctx.gl)
	ctx.fn_blendEquation = ctx.gl.Get("blendEquation").Call("bind", ctx.gl)
	ctx.fn_blendFunc = ctx.gl.Get("blendFunc").Call("bind", ctx.gl)
	ctx.fn_blitFramebuffer = ctx.gl.Get("blitFramebuffer").Call("bind", ctx.gl)
	ctx.fn_bufferData = ctx.gl.Get("bufferData").Call("bind", ctx.gl)
	ctx.fn_bufferSubData = ctx.gl.Get("bufferSubData").Call("bind", ctx.gl)
	ctx.fn_checkFramebufferStatus = ctx.gl.Get("checkFramebufferStatus").Call("bind", ctx.gl)
	ctx.fn_clear = ctx.gl.Get("clear").Call("bind", ctx.gl)
	ctx.fn_clearColor = ctx.gl.Get("clearColor").Call("bind", ctx.gl)
	ctx.fn_compileShader = ctx.gl.Get("compileShader").Call("bind", ctx.gl)
	ctx.fn_createBuffer = ctx.gl.Get("createBuffer").Call("bind", ctx.gl)
	ctx.fn_createFramebuffer = ctx.gl.Get("createFramebuffer").Call("bind", ctx.gl)
	ctx.fn_createProgram = ctx.gl.Get("createProgram").Call("bind", ctx.gl)
	ctx.fn_createRenderbuffer = ctx.gl.Get("createRenderbuffer").Call("bind", ctx.gl)
	ctx.fn_createShader = ctx.gl.Get("createShader").Call("bind", ctx.gl)
	ctx.fn_createTexture = ctx.gl.Get("createTexture").Call("bind", ctx.gl)
	ctx.fn_createVertexArray = ctx.gl.Get("createVertexArray").Call("bind", ctx.gl)
	ctx.fn_deleteBuffer = ctx.gl.Get("deleteBuffer").Call("bind", ctx.gl)
	ctx.fn_deleteFramebuffer = ctx.gl.Get("deleteFramebuffer").Call("bind", ctx.gl)
	ctx.fn_deleteRenderbuffer = ctx.gl.Get("deleteRenderbuffer").Call("bind", ctx.gl)
	ctx.fn_deleteShader = ctx.gl.Get("deleteShader").Call("bind", ctx.gl)
	ctx.fn_deleteTexture = ctx.gl.Get("deleteTexture").Call("bind", ctx.gl)
	ctx.fn_deleteVertexArray = ctx.gl.Get("deleteVertexArray").Call("bind", ctx.gl)
	ctx.fn_depthFunc = ctx.gl.Get("depthFunc").Call("bind", ctx.gl)
	ctx.fn_depthMask = ctx.gl.Get("depthMask").Call("bind", ctx.gl)
	ctx.fn_disable = ctx.gl.Get("disable").Call("bind", ctx.gl)
	ctx.fn_drawArrays = ctx.gl.Get("drawArrays").Call("bind", ctx.gl)
	ctx.fn_drawBuffers = ctx.gl.Get("drawBuffers").Call("bind", ctx.gl)
	ctx.fn_drawElements = ctx.gl.Get("drawElements").Call("bind", ctx.gl)
	ctx.fn_drawElementsInstanced = ctx.gl.Get("drawElementsInstanced").Call("bind", ctx.gl)
	ctx.fn_cullFace = ctx.gl.Get("cullFace").Call("bind", ctx.gl)
	ctx.fn_enable = ctx.gl.Get("enable").Call("bind", ctx.gl)
	ctx.fn_enableVertexAttribArray = ctx.gl.Get("enableVertexAttribArray").Call("bind", ctx.gl)
	ctx.fn_framebufferRenderbuffer = ctx.gl.Get("framebufferRenderbuffer").Call("bind", ctx.gl)
	ctx.fn_framebufferTexture2D = ctx.gl.Get("framebufferTexture2D").Call("bind", ctx.gl)
	ctx.fn_framebufferTextureLayer = ctx.gl.Get("framebufferTextureLayer").Call("bind", ctx.gl)
	ctx.fn_copyTexSubImage3D = ctx.gl.Get("copyTexSubImage3D").Call("bind", ctx.gl)
	ctx.fn_generateMipmap = ctx.gl.Get("generateMipmap").Call("bind", ctx.gl)
	ctx.fn_getExtension = ctx.gl.Get("getExtension").Call("bind", ctx.gl)
	ctx.fn_getParameter = ctx.gl.Get("getParameter").Call("bind", ctx.gl)
	ctx.fn_getProgramInfoLog = ctx.gl.Get("getProgramInfoLog").Call("bind", ctx.gl)
	ctx.fn_getProgramParameter = ctx.gl.Get("getProgramParameter").Call("bind", ctx.gl)
	ctx.fn_getShaderInfoLog = ctx.gl.Get("getShaderInfoLog").Call("bind", ctx.gl)
	ctx.fn_getShaderParameter = ctx.gl.Get("getShaderParameter").Call("bind", ctx.gl)
	ctx.fn_getUniformBlockIndex = ctx.gl.Get("getUniformBlockIndex").Call("bind", ctx.gl)
	ctx.fn_getUniformLocation = ctx.gl.Get("getUniformLocation").Call("bind", ctx.gl)
	ctx.fn_linkProgram = ctx.gl.Get("linkProgram").Call("bind", ctx.gl)
	ctx.fn_polygonOffset = ctx.gl.Get("polygonOffset").Call("bind", ctx.gl)
	ctx.fn_readBuffer = ctx.gl.Get("readBuffer").Call("bind", ctx.gl)
	ctx.fn_renderbufferStorage = ctx.gl.Get("renderbufferStorage").Call("bind", ctx.gl)
	ctx.fn_renderbufferStorageMultisample = ctx.gl.Get("renderbufferStorageMultisample").Call("bind", ctx.gl)
	ctx.fn_scissor = ctx.gl.Get("scissor").Call("bind", ctx.gl)
	ctx.fn_shaderSource = ctx.gl.Get("shaderSource").Call("bind", ctx.gl)
	ctx.fn_texImage2D = ctx.gl.Get("texImage2D").Call("bind", ctx.gl)
	ctx.fn_texImage3D = ctx.gl.Get("texImage3D").Call("bind", ctx.gl)
	ctx.fn_texParameterf = ctx.gl.Get("texParameterf").Call("bind", ctx.gl)
	ctx.fn_texParameteri = ctx.gl.Get("texParameteri").Call("bind", ctx.gl)
	ctx.fn_texSubImage2D = ctx.gl.Get("texSubImage2D").Call("bind", ctx.gl)
	ctx.fn_texSubImage3D = ctx.gl.Get("texSubImage3D").Call("bind", ctx.gl)
	ctx.fn_uniform1f = ctx.gl.Get("uniform1f").Call("bind", ctx.gl)
	ctx.fn_uniform1i = ctx.gl.Get("uniform1i").Call("bind", ctx.gl)
	ctx.fn_uniform1iv = ctx.gl.Get("uniform1iv").Call("bind", ctx.gl)
	ctx.fn_uniform2f = ctx.gl.Get("uniform2f").Call("bind", ctx.gl)
	ctx.fn_uniform3f = ctx.gl.Get("uniform3f").Call("bind", ctx.gl)
	ctx.fn_uniform3fv = ctx.gl.Get("uniform3fv").Call("bind", ctx.gl)
	ctx.fn_uniform4f = ctx.gl.Get("uniform4f").Call("bind", ctx.gl)
	ctx.fn_uniformBlockBinding = ctx.gl.Get("uniformBlockBinding").Call("bind", ctx.gl)
	ctx.fn_uniformMatrix4fv = ctx.gl.Get("uniformMatrix4fv").Call("bind", ctx.gl)
	ctx.fn_useProgram = ctx.gl.Get("useProgram").Call("bind", ctx.gl)
	ctx.fn_vertexAttribDivisor = ctx.gl.Get("vertexAttribDivisor").Call("bind", ctx.gl)
	ctx.fn_vertexAttribPointer = ctx.gl.Get("vertexAttribPointer").Call("bind", ctx.gl)
	ctx.fn_viewport = ctx.gl.Get("viewport").Call("bind", ctx.gl)
	ctx.fn_getQueryParameter = ctx.gl.Get("getQueryParameter").Call("bind", ctx.gl)
	ctx.fn_createQuery = ctx.gl.Get("createQuery").Call("bind", ctx.gl)
	ctx.fn_deleteQuery = ctx.gl.Get("deleteQuery").Call("bind", ctx.gl)
	ctx.fn_beginQuery = ctx.gl.Get("beginQuery").Call("bind", ctx.gl)
	ctx.fn_endQuery = ctx.gl.Get("endQuery").Call("bind", ctx.gl)
	ctx.fn_colorMask = ctx.gl.Get("colorMask").Call("bind", ctx.gl)
	ctx.fn_multiDrawElements = js.Global().Call("eval", fnMultiDrawElements)

	return ctx
}

// initJSTypes binds JS TypedArray constructors and scratch buffers once.
func (d *Context) initJSTypes() {
	d.jsArrayBuffer = js.Global().Get("ArrayBuffer")
	d.jsInt8Array = js.Global().Get("Int8Array")
	d.jsUint8Array = js.Global().Get("Uint8Array")
	d.jsInt16Array = js.Global().Get("Int16Array")
	d.jsUint16Array = js.Global().Get("Uint16Array")
	d.jsInt32Array = js.Global().Get("Int32Array")
	d.jsUint32Array = js.Global().Get("Uint32Array")
	d.jsFloat32Array = js.Global().Get("Float32Array")
	d.jsConsole = js.Global().Get("console")

	d.scratchMatrixBuffer = d.jsFloat32Array.New(16)
	d.scratchMatrixBytes = d.jsUint8Array.New(d.scratchMatrixBuffer.Get("buffer"))
	d.scratch3fvBuffer = d.jsFloat32Array.New(3)
	d.scratch3fvBytes = d.jsUint8Array.New(d.scratch3fvBuffer.Get("buffer"))
}

// Setup initializes the rendering context for the given renderer and propagates setup errors from the underlying window.
func (d *Context) Setup(r api.IRender) error {
	if err := d.win.Setup(r); err != nil {
		return err
	}
	return nil
}

// Start initializes and begins the operation of the associated window.
func (d *Context) Start() {
	d.win.Start()
}

// getSliceBytes converts various slice types (e.g., []float32, []uint32, []uint8, []int32) to a byte slice representation.
func (d *Context) getSliceBytes(data interface{}) []byte {
	switch v := data.(type) {
	case []float32:
		if len(v) == 0 {
			return nil
		}
		return unsafe.Slice((*byte)(unsafe.Pointer(&v[0])), len(v)*4)
	case []uint32:
		if len(v) == 0 {
			return nil
		}
		return unsafe.Slice((*byte)(unsafe.Pointer(&v[0])), len(v)*4)
	case []uint8:
		return v
	case []int32:
		if len(v) == 0 {
			return nil
		}
		return unsafe.Slice((*byte)(unsafe.Pointer(&v[0])), len(v)*4)
	case []uint16:
		if len(v) == 0 {
			return nil
		}
		return unsafe.Slice((*byte)(unsafe.Pointer(&v[0])), len(v)*2)
	}
	return nil
}

// ActiveTexture selects the active texture unit for subsequent texture state modifications.
func (d *Context) ActiveTexture(texture uint32) {
	d.fn_activeTexture.Invoke(texture)
}

// AttachShader associates a compiled shader object to a program object for linking in a graphics rendering pipeline.
func (d *Context) AttachShader(program uint32, shader uint32) {
	programObj := d.programs.Get(program)
	shaderObj := d.shaders.Get(shader)
	shaderType := d.fn_getShaderParameter.Invoke(shaderObj, 0x8B4F) // GL_SHADER_TYPE

	fmt.Printf(
		"AttachShader: program=%d shader=%d type=%d program=%s shader=%s\n",
		program,
		shader,
		shaderType.Int(),
		programObj.String(),
		shaderObj.String(),
	)

	//d.fn_attachShader.Invoke(programObj, shaderObj)

	d.fn_attachShader.Invoke(d.programs.Get(program), d.shaders.Get(shader))
}

// BindBuffer binds a given buffer object to a specified target for subsequent GPU operations.
func (d *Context) BindBuffer(target uint32, buffer uint32) {
	d.fn_bindBuffer.Invoke(target, d.buffers.Get(buffer))
}

// BindBufferBase binds a buffer object to an indexed buffer target.
func (d *Context) BindBufferBase(target uint32, index uint32, buffer uint32) {
	d.fn_bindBufferBase.Invoke(target, index, d.buffers.Get(buffer))
}

// BindFramebuffer binds the specified framebuffer to the given target within the WebGL rendering context.
func (d *Context) BindFramebuffer(target uint32, framebuffer uint32) {
	d.fn_bindFramebuffer.Invoke(target, d.fbos.Get(framebuffer))
}

// BindRenderbuffer binds a renderbuffer to the specified renderbuffer target within the current graphics context.
func (d *Context) BindRenderbuffer(target uint32, renderbuffer uint32) {
	d.fn_bindRenderbuffer.Invoke(target, d.rbos.Get(renderbuffer))
}

// BindTexture binds a named texture to a specified target in the WebGL rendering context.
func (d *Context) BindTexture(target uint32, texture uint32) {
	if target == 0x9100 { // TEXTURE_2D_MULTISAMPLE
		target = 0x0DE1 // TEXTURE_2D
	}
	d.fn_bindTexture.Invoke(target, d.textures.Get(texture))
}

// BindVertexArray binds the specified vertex array object, enabling its state for subsequent rendering operations.
func (d *Context) BindVertexArray(array uint32) {
	d.fn_bindVertexArray.Invoke(d.vaos.Get(array))
}

// BlendEquation sets the blend equation mode, controlling how source and destination colors are combined.
func (d *Context) BlendEquation(mode uint32) {
	d.fn_blendEquation.Invoke(mode)
}

// BlendFunc sets the blending factors for source and destination in the rendering pipeline.
func (d *Context) BlendFunc(sfactor uint32, dfactor uint32) {
	d.fn_blendFunc.Invoke(sfactor, dfactor)
}

// BlitFramebuffer transfers a block of pixels from one framebuffer to another with specified source and destination bounds.
// srcX0, srcY0, srcX1, srcY1 define the source rectangle bounds in the framebuffer.
// dstX0, dstY0, dstX1, dstY1 define the destination rectangle bounds in the framebuffer.
// mask specifies which buffers to copy, such as color, depth, or stencil buffers.
// filter specifies the interpolation to apply during scaling, such as nearest or linear filtering.
// This method is commonly used for resolving multisampled framebuffers or copying pixels between framebuffers.
func (d *Context) BlitFramebuffer(srcX0 int32, srcY0 int32, srcX1 int32, srcY1 int32, dstX0 int32, dstY0 int32, dstX1 int32, dstY1 int32, mask uint32, filter uint32) {
	d.fn_blitFramebuffer.Invoke(srcX0, srcY0, srcX1, srcY1, dstX0, dstY0, dstX1, dstY1, mask, filter)
}

// BufferData uploads data to a buffer object for the specified target with the given usage pattern.
func (d *Context) BufferData(target uint32, size int, data unsafe.Pointer, usage uint32) {
	if size <= 0 {
		d.fn_bufferData.Invoke(target, 0, usage)
		return
	}
	if data == nil || uintptr(data) == 0 {
		d.fn_bufferData.Invoke(target, size, usage)
		return
	}
	bytes := d.resolveUploadBytes(size, data)
	if len(bytes) == 0 {
		d.fn_bufferData.Invoke(target, size, usage)
		return
	}
	jsArr := d.scratch.typedView(d, bytes, 0x1401)
	d.fn_bufferData.Invoke(target, jsArr, usage)
}

// BufferSubData updates a subset of a buffer object's data store with new data from a specified source in memory.
// target specifies the target buffer object.
// offset specifies the offset into the buffer object's data store where to begin replacement.
// size specifies the size in bytes of the data store region being replaced.
// data specifies a pointer to the source data in memory.
func (d *Context) BufferSubData(target uint32, offset int, size int, data unsafe.Pointer) {
	if data == nil || uintptr(data) == 0 || size <= 0 {
		return
	}
	bytes := d.resolveUploadBytes(size, data)
	if len(bytes) == 0 {
		return
	}
	jsArr := d.scratch.typedView(d, bytes, 0x1401)
	d.fn_bufferSubData.Invoke(target, offset, jsArr)
}

// CheckFramebufferStatus queries the completeness status of a framebuffer object for the specified target.
func (d *Context) CheckFramebufferStatus(target uint32) uint32 {
	status := d.fn_checkFramebufferStatus.Invoke(int(target))
	return uint32(status.Int())
}

// Clear resets the specified bits in the context state based on the provided mask.
func (d *Context) Clear(mask uint32) {
	d.fn_clear.Invoke(mask)
}

// ClearColor sets the color used to clear the color buffer with specified red, green, blue, and alpha values.
func (d *Context) ClearColor(red float32, green float32, blue float32, alpha float32) {
	d.fn_clearColor.Invoke(red, green, blue, alpha)
}

// CullFace specifies whether front- or back-facing facets are candidates for culling.
func (d *Context) CullFace(mode uint32) {
	d.fn_cullFace.Invoke(mode)
}

// CompileShader compiles the specified shader within the current graphics context.
func (d *Context) CompileShader(shader uint32) {
	d.fn_compileShader.Invoke(d.shaders.Get(shader))
}

// CreateProgram creates a new shader program, adds it to the internal program manager, and returns its unique ID.
func (d *Context) CreateProgram() uint32 {
	obj := d.fn_createProgram.Invoke()
	id := d.programs.Add(obj)
	fmt.Printf(
		"CreateProgram: id=%d JS=%s\n",
		id,
		obj.String(),
	)
	return id
}

// CreateShader creates a shader of the specified type and returns its unique identifier from the shader registry.
func (d *Context) CreateShader(xtype uint32) uint32 {
	obj := d.fn_createShader.Invoke(xtype)
	id := d.shaders.Add(obj)
	shaderType := d.fn_getShaderParameter.Invoke(obj, 0x8B4F) // GL_SHADER_TYPE
	fmt.Printf(
		"CreateShader: GL type=%d id=%d JS type=%d\n",
		xtype,
		id,
		shaderType.Int(),
	)
	return id
}

// DeleteFramebuffers deletes framebuffer objects referenced by the IDs in the provided array.
// n specifies the number of framebuffers to delete, and framebuffers points to the IDs of the framebuffers to delete.
func (d *Context) DeleteFramebuffers(n int32, framebuffers *uint32) {
	arr := unsafe.Slice(framebuffers, n)
	for i := int32(0); i < n; i++ {
		d.fn_deleteFramebuffer.Invoke(d.fbos.Get(arr[i]))
		d.fbos.Remove(arr[i])
	}
}

// DeleteRenderbuffers deletes renderbuffer objects identified by the specified slices of renderbuffer names.
// The parameter `n` specifies the number of renderbuffers to delete, and `renderbuffers` points to the list of names.
func (d *Context) DeleteRenderbuffers(n int32, renderbuffers *uint32) {
	arr := unsafe.Slice(renderbuffers, n)
	for i := int32(0); i < n; i++ {
		d.fn_deleteRenderbuffer.Invoke(d.rbos.Get(arr[i]))
		d.rbos.Remove(arr[i])
	}
}

// DeleteShader deletes the specified shader from the WebGL context but retains its reference for OpenGL lifetime semantics.
func (d *Context) DeleteShader(shader uint32) {
	shaderObj := d.shaders.Get(shader)
	if shaderObj.IsNull() || shaderObj.IsUndefined() {
		return
	}
	d.fn_deleteShader.Invoke(shaderObj)
	// Do not remove the shader from the tracker or recycle its ID here.
	// OpenGL allows a deleted shader to remain attached to programs, and
	// the engine may reuse the same shader handle for subsequent programs.
	// Keeping the WebGLShader object associated with the virtual handle
	// preserves this OpenGL lifetime semantics.
	//d.shaders.Remove(shader)
}

// DeleteTextures deletes a number of textures specified by the `n` parameter, referenced by the `textures` pointer.
func (d *Context) DeleteTextures(n int32, textures *uint32) {
	arr := unsafe.Slice(textures, n)
	for i := int32(0); i < n; i++ {
		d.fn_deleteTexture.Invoke(d.textures.Get(arr[i]))
		d.textures.Remove(arr[i])
	}
}

// DeleteBuffers deletes named buffer objects.
func (d *Context) DeleteBuffers(n int32, buffers *uint32) {
	arr := unsafe.Slice(buffers, n)
	for i := int32(0); i < n; i++ {
		d.fn_deleteBuffer.Invoke(d.buffers.Get(arr[i]))
		d.buffers.Remove(arr[i])
	}
}

// DeleteVertexArrays deletes vertex array objects.
func (d *Context) DeleteVertexArrays(n int32, arrays *uint32) {
	arr := unsafe.Slice(arrays, n)
	for i := int32(0); i < n; i++ {
		d.fn_deleteVertexArray.Invoke(d.vaos.Get(arr[i]))
		d.vaos.Remove(arr[i])
	}
}

// DepthFunc sets the function used for depth buffer comparisons to control whether a fragment passes the depth test.
func (d *Context) DepthFunc(xfunc uint32) {
	d.fn_depthFunc.Invoke(xfunc)
}

// DepthMask sets whether writing into the depth buffer is enabled or disabled based on the given boolean flag.
func (d *Context) DepthMask(flag bool) {
	d.fn_depthMask.Invoke(flag)
}

// Disable disables a specific capability for the given context based on the provided capability identifier.
func (d *Context) Disable(cap uint32) {
	if cap == 0x864F { // DEPTH_CLAMP
		return
	}
	d.fn_disable.Invoke(cap)
}

// DrawArrays renders primitives from array data based on the specified mode, starting index, and number of vertices.
func (d *Context) DrawArrays(mode uint32, first int32, count int32) {
	d.fn_drawArrays.Invoke(mode, first, count)
}

// DrawBuffer sets the destination buffer for rendering operations.
func (d *Context) setDrawBuffers(bufs []uint32) {
	if len(bufs) == 0 {
		arr := d.jsUint32Array.New(0)
		d.fn_drawBuffers.Invoke(arr)
		return
	}
	maxIndex := 0
	for _, buf := range bufs {
		if buf < glColorAttachment0 {
			continue
		}

		index := int(buf - glColorAttachment0)
		if index > maxIndex {
			maxIndex = index
		}
	}

	arr := d.jsUint32Array.New(maxIndex + 1)
	for i := 0; i <= maxIndex; i++ {
		arr.SetIndex(i, int(glNone))
	}
	for _, buf := range bufs {
		if buf == glNone {
			continue
		}
		if buf < glColorAttachment0 {
			continue
		}
		index := int(buf - glColorAttachment0)
		arr.SetIndex(index, int(buf))
	}
	d.fn_drawBuffers.Invoke(arr)
}

func (d *Context) DrawBuffer(buf uint32) {
	d.setDrawBuffers([]uint32{buf})
}

func (d *Context) DrawBuffers(n int32, bufs *uint32) {
	slice := unsafe.Slice(bufs, n)
	d.setDrawBuffers(slice)
}

// Enable enables the specified capability for the current context, identified by the provided cap parameter.
func (d *Context) Enable(cap uint32) {
	if cap == 0x864F || cap == 0x809D { // DEPTH_CLAMP, MULTISAMPLE
		return
	}
	d.fn_enable.Invoke(cap)
}

// EnableVertexAttribArray enables a generic vertex attribute array at the specified index.
func (d *Context) EnableVertexAttribArray(index uint32) {
	d.fn_enableVertexAttribArray.Invoke(index)
}

// FramebufferRenderbuffer attaches a renderbuffer to a framebuffer object at a specific attachment point.
func (d *Context) FramebufferRenderbuffer(target uint32, attachment uint32, renderbuffertarget uint32, renderbuffer uint32) {
	d.fn_framebufferRenderbuffer.Invoke(target, attachment, renderbuffertarget, d.rbos.Get(renderbuffer))
}

// FramebufferTexture2D attaches a texture image to a framebuffer at the specified attachment point and mipmap level.
func (d *Context) FramebufferTexture2D(target uint32, attachment uint32, textarget uint32, texture uint32, level int32) {
	if textarget == 0x9100 { // TEXTURE_2D_MULTISAMPLE
		textarget = 0x0DE1 // TEXTURE_2D
	}
	d.fn_framebufferTexture2D.Invoke(target, attachment, textarget, d.textures.Get(texture), level)
}

// FramebufferTextureLayer attaches a single layer of a texture array or 3D texture to a framebuffer attachment.
func (d *Context) FramebufferTextureLayer(target uint32, attachment uint32, texture uint32, level int32, layer int32) {
	d.fn_framebufferTextureLayer.Invoke(target, attachment, d.textures.Get(texture), level, layer)
}

// CopyTexSubImage3D copies a two-dimensional texture subimage from the read framebuffer into a 3D or array texture layer.
func (d *Context) CopyTexSubImage3D(target uint32, level int32, xoffset int32, yoffset int32, zoffset int32, x int32, y int32, width int32, height int32) {
	d.fn_copyTexSubImage3D.Invoke(target, level, xoffset, yoffset, zoffset, x, y, width, height)
}

// GenBuffers generates n buffer object names and stores them in the provided buffers pointer.
func (d *Context) GenBuffers(n int32, buffers *uint32) {
	arr := unsafe.Slice(buffers, n)
	for i := int32(0); i < n; i++ {
		arr[i] = d.buffers.Add(d.fn_createBuffer.Invoke())
	}
}

// GenFramebuffers generates n framebuffer object names and stores them in the memory pointed to by framebuffers.
func (d *Context) GenFramebuffers(n int32, framebuffers *uint32) {
	arr := unsafe.Slice(framebuffers, n)
	for i := int32(0); i < n; i++ {
		arr[i] = d.fbos.Add(d.fn_createFramebuffer.Invoke())
	}
}

// GenRenderbuffers generates n renderbuffer object names and stores them in the memory pointed to by renderbuffers.
func (d *Context) GenRenderbuffers(n int32, renderbuffers *uint32) {
	arr := unsafe.Slice(renderbuffers, n)
	for i := int32(0); i < n; i++ {
		arr[i] = d.rbos.Add(d.fn_createRenderbuffer.Invoke())
	}
}

// GenTextures generates texture objects and stores their identifiers in the provided textures pointer.
func (d *Context) GenTextures(n int32, textures *uint32) {
	arr := unsafe.Slice(textures, n)
	for i := int32(0); i < n; i++ {
		arr[i] = d.textures.Add(d.fn_createTexture.Invoke())
	}
}

// GenVertexArrays generates `n` vertex array objects and stores their IDs in the memory pointed to by `arrays`.
func (d *Context) GenVertexArrays(n int32, arrays *uint32) {
	arr := unsafe.Slice(arrays, n)
	for i := int32(0); i < n; i++ {
		arr[i] = d.vaos.Add(d.fn_createVertexArray.Invoke())
	}
}

// GenerateMipmap generates mipmaps for the specified texture target to enhance rendering performance and visual quality.
func (d *Context) GenerateMipmap(target uint32) {
	d.fn_generateMipmap.Invoke(target)
}

// GetFloatv retrieves the value or values of a specified floating-point state variable.
// pname specifies the state variable to query, and data is a pointer where the result is stored.
func (d *Context) GetFloatv(pname uint32, data *float32) {
	if pname == 0x84FF {
		ext := d.fn_getExtension.Invoke("EXT_texture_filter_anisotropic")
		d.fn_getExtension.Invoke("EXT_color_buffer_float")
		d.fn_getExtension.Invoke("OES_texture_float_linear")
		if ext.IsNull() || ext.IsUndefined() {
			ext = d.fn_getExtension.Invoke("MOZ_EXT_texture_filter_anisotropic")
		}
		if ext.IsNull() || ext.IsUndefined() {
			ext = d.fn_getExtension.Invoke("WEBKIT_EXT_texture_filter_anisotropic")
		}
		if !ext.IsNull() && !ext.IsUndefined() {
			maxAniso := d.fn_getParameter.Invoke(ext.Get("MAX_TEXTURE_MAX_ANISOTROPY_EXT"))
			if !maxAniso.IsUndefined() {
				*data = float32(maxAniso.Float())
				return
			}
		}
		*data = 1.0
		return
	}
	v := d.fn_getParameter.Invoke(pname)
	if !v.IsUndefined() && !v.IsNull() {
		if v.Type() == js.TypeNumber {
			*data = float32(v.Float())
		}
	}
}

// GetProgramiv retrieves a parameter from a program object, such as its link status or active attribute count.
func (d *Context) GetProgramiv(program uint32, pname uint32, params *int32) {
	val := d.fn_getProgramParameter.Invoke(d.programs.Get(program), pname)
	if val.Type() == js.TypeBoolean {
		if val.Bool() {
			*params = 1
		} else {
			*params = 0
			if pname == 0x8B82 { // LINK_STATUS
				log := d.fn_getProgramInfoLog.Invoke(d.programs.Get(program))
				if !log.IsUndefined() && !log.IsNull() {
					fmt.Println("CRITICAL LINK ERROR:", log.String())
				}
			}
		}
	} else if val.Type() == js.TypeNumber {
		*params = int32(val.Int())
	} else {
		*params = 0
	}
}

// GetShaderInfoLog retrieves the information log for a shader object, including messages from the shader compilation process.
func (d *Context) GetShaderInfoLog(shader uint32, bufSize int32, length *int32, infoLog *uint8) {
	log := d.fn_getShaderInfoLog.Invoke(d.shaders.Get(shader))
	if !log.IsUndefined() && !log.IsNull() {
		str := log.String()
		if str != "" {
			fmt.Println("Shader Compile Error:", str)
		}
	}
}

// GetShaderiv retrieves a parameter value from a shader object.
// The parameter is specified by pname, and the result is stored in params.
// Shader is the name of the shader object to query.
func (d *Context) GetShaderiv(shader uint32, pname uint32, params *int32) {
	val := d.fn_getShaderParameter.Invoke(d.shaders.Get(shader), pname)
	if val.Type() == js.TypeBoolean {
		if val.Bool() {
			*params = 1
		} else {
			*params = 0
			if pname == 0x8B81 { // COMPILE_STATUS
				log := d.fn_getShaderInfoLog.Invoke(d.shaders.Get(shader))
				if !log.IsUndefined() && !log.IsNull() {
					d.jsConsole.Call("error", "Shader Compile Error:", log.String())
				}
			}
		}
	} else if val.Type() == js.TypeNumber {
		*params = int32(val.Int())
	} else {
		*params = 0
	}
}

// GetUniformBlockIndex retrieves the index of a uniform block within a program by its name.
func (d *Context) GetUniformBlockIndex(program uint32, uniformBlockName *uint8) uint32 {
	d.ptrMutex.Lock()
	val, ok := d.ptrMap[uintptr(unsafe.Pointer(uniformBlockName))]
	d.ptrMutex.Unlock()

	strName := ""
	if ok && val != nil {
		strName = val.(string)
	}
	strName = strings.ReplaceAll(strName, "\x00", "")

	loc := d.fn_getUniformBlockIndex.Invoke(d.programs.Get(program), strName)
	if loc.Type() == js.TypeNumber {
		return uint32(loc.Int())
	}
	return 0xFFFFFFFF // GL_INVALID_INDEX
}

// GetUniformLocation retrieves the location of a uniform variable within a given WebGL program object.
// Returns the index of the uniform or -1 if the uniform does not exist.
func (d *Context) GetUniformLocation(program uint32, name *uint8) int32 {
	d.ptrMutex.Lock()
	val, ok := d.ptrMap[uintptr(unsafe.Pointer(name))]
	d.ptrMutex.Unlock()

	strName := ""
	if ok && val != nil {
		strName = val.(string)
	}
	strName = strings.ReplaceAll(strName, "\x00", "")

	loc := d.fn_getUniformLocation.Invoke(d.programs.Get(program), strName)
	if loc.IsNull() || loc.IsUndefined() {
		return -1
	}
	d.uniforms = append(d.uniforms, loc)
	return int32(len(d.uniforms) - 1)
}

// Init initializes the Context and prepares it for use, returning an error if the initialization fails.
func (d *Context) Init() error {
	return nil
}

// LinkProgram links a compiled shader program, making it executable within the current OpenGL rendering context.
func (d *Context) LinkProgram(program uint32) {
	d.fn_linkProgram.Invoke(d.programs.Get(program))
}

func (d *Context) MultiDrawElements(mode uint32, count *int32, xtype uint32, indices *unsafe.Pointer, drawcount int32) {
	if drawcount <= 0 {
		return
	}

	ptrSlice := unsafe.Slice(indices, drawcount)

	// Assicuriamoci che il buffer di scratch sia capiente abbastanza (zero-alloc a regime)
	if int32(len(d.scratchOffsets)) < drawcount {
		d.scratchOffsets = make([]uint32, drawcount*2) // *2 per ridurre eventuali re-allocazioni
	}

	// Estrazione corretta: casta il puntatore a uintptr, poi a uint32
	for i := int32(0); i < drawcount; i++ {
		d.scratchOffsets[i] = uint32(uintptr(ptrSlice[i]))
	}

	cBytes := unsafe.Slice((*byte)(unsafe.Pointer(count)), int(drawcount)*4)
	oBytes := unsafe.Slice((*byte)(unsafe.Pointer(&d.scratchOffsets[0])), int(drawcount)*4)

	counts32 := d.scratch.typedView(d, cBytes, 0x1404)
	offsets32 := d.scratchAux.typedView(d, oBytes, 0x1405)

	// Esecuzione batch interamente gestita nel loop JS
	d.fn_multiDrawElements.Invoke(d.gl, mode, counts32, xtype, offsets32, drawcount)
}

// MultiDrawElements renders multiple sets of primitives by specifying multiple indices, counts, and modes in a single call.
// mode specifies the kind of primitives to render.
// count is a pointer to an array specifying the number of elements to render per draw call.
// xtype specifies the type of data in the indices array (e.g., GL_UNSIGNED_BYTE, GL_UNSIGNED_SHORT, GL_UNSIGNED_INT).
// indices is a pointer to the starting point of each index array.
// drawcount specifies the number of draw calls to execute.
func (d *Context) MultiDrawElementsSlow(mode uint32, count *int32, xtype uint32, indices *unsafe.Pointer, drawcount int32) {
	c_arr := unsafe.Slice(count, drawcount)
	i_arr := unsafe.Slice(indices, drawcount)
	for i := int32(0); i < drawcount; i++ {
		d.fn_drawElements.Invoke(mode, c_arr[i], xtype, uintptr(i_arr[i]))
	}
}

// PolygonOffset sets the scale and units used to calculate depth offset for polygons to avoid depth-fighting.
func (d *Context) PolygonOffset(factor float32, units float32) {
	d.fn_polygonOffset.Invoke(factor, units)
}

// Ptr registers the given data and returns an unsafe.Pointer that can be used to reference it in memory.
func (d *Context) Ptr(data interface{}) unsafe.Pointer {
	if data == nil {
		return nil
	}
	switch v := data.(type) {
	case unsafe.Pointer:
		return v
	case []float32:
		if len(v) == 0 {
			return nil
		}
		ptr := unsafe.Pointer(&v[0])
		d.ptrMutex.Lock()
		d.ptrMap[uintptr(ptr)] = data
		d.ptrMutex.Unlock()
		return ptr
	case []uint32:
		if len(v) == 0 {
			return nil
		}
		ptr := unsafe.Pointer(&v[0])
		d.ptrMutex.Lock()
		d.ptrMap[uintptr(ptr)] = data
		d.ptrMutex.Unlock()
		return ptr
	case []byte:
		if len(v) == 0 {
			return nil
		}
		ptr := unsafe.Pointer(&v[0])
		d.ptrMutex.Lock()
		d.ptrMap[uintptr(ptr)] = data
		d.ptrMutex.Unlock()
		return ptr
	case []int32:
		if len(v) == 0 {
			return nil
		}
		ptr := unsafe.Pointer(&v[0])
		d.ptrMutex.Lock()
		d.ptrMap[uintptr(ptr)] = data
		d.ptrMutex.Unlock()
		return ptr
	case []uint16:
		if len(v) == 0 {
			return nil
		}
		ptr := unsafe.Pointer(&v[0])
		d.ptrMutex.Lock()
		d.ptrMap[uintptr(ptr)] = data
		d.ptrMutex.Unlock()
		return ptr
	default:
		d.ptrMutex.Lock()
		defer d.ptrMutex.Unlock()
		b := new(byte)
		ptr := unsafe.Pointer(b)
		d.ptrMap[uintptr(ptr)] = data
		return ptr
	}
}

// PtrOffset returns a pointer calculated by applying the given offset to the base address of the context.
func (d *Context) PtrOffset(offset int) unsafe.Pointer {
	return unsafe.Pointer(uintptr(offset))
}

// ReadBuffer binds a buffer object to a source target for the current context.
func (d *Context) ReadBuffer(src uint32) {
	d.fn_readBuffer.Invoke(src)
}

// RenderbufferStorage defines storage parameters for a renderbuffer object currently bound to the specified target.
// target specifies the target of the operation, typically gl.RENDERBUFFER.
// internalformat specifies the internal format to use for the renderbuffer's storage.
// width specifies the width of the renderbuffer in pixels.
// height specifies the height of the renderbuffer in pixels.
func (d *Context) RenderbufferStorage(target uint32, internalformat uint32, width int32, height int32) {
	d.fn_renderbufferStorage.Invoke(target, internalformat, width, height)
}

// RenderbufferStorageMultisample specifies storage format and dimensions for a multisample renderbuffer object.
func (d *Context) RenderbufferStorageMultisample(target uint32, samples int32, internalformat uint32, width int32, height int32) {
	d.fn_renderbufferStorageMultisample.Invoke(target, samples, internalformat, width, height)
}

// Scissor defines the scissor box for pixels that pass the scissor test.
func (d *Context) Scissor(x int32, y int32, width int32, height int32) {
	d.fn_scissor.Invoke(x, y, width, height)
}

// ShaderSource sets the source code in a shader object to the specified string array.
func (d *Context) ShaderSource(shader uint32, count int32, xstring **uint8, length *int32) {
	const version = "#version 300 es"

	d.ptrMutex.Lock()
	val, ok := d.ptrMap[uintptr(unsafe.Pointer(xstring))]
	d.ptrMutex.Unlock()

	source := ""
	if ok && val != nil {
		source = val.(string)
	}

	// Remove embedded NUL characters.
	source = strings.ReplaceAll(source, "\x00", "")

	// Convert GLSL version from desktop OpenGL to OpenGL ES.
	if !strings.Contains(source, version) {
		source = strings.ReplaceAll(source, "#version 330 core", version)
	}

	// Collect missing precision specifiers.
	precisionSpecifiers := []string{
		"precision highp sampler2DShadow;",
		"precision highp sampler2D;",
		"precision highp sampler2DArray;",
		"precision highp samplerCube;",
		"precision highp usampler2D;",
		"precision highp int;",
		"precision highp float;",
	}

	var missing []string

	for _, specifier := range precisionSpecifiers {
		if !strings.Contains(source, specifier) {
			missing = append(missing, specifier)
		}
	}

	// Inject all missing precision specifiers at once.
	if len(missing) > 0 {
		source = strings.Replace(source, version, version+"\n"+strings.Join(missing, "\n"), 1)
	}

	//d.jsConsole.Call("info", source)

	d.fn_shaderSource.Invoke(d.shaders.Get(shader), source)
}

// Str converts the provided string into a pointer to a uint8 and returns it, enabling compatibility with C-style strings.
func (d *Context) Str(str string) *uint8 {
	d.ptrMutex.Lock()
	defer d.ptrMutex.Unlock()
	b := new(uint8)
	ptr := (*uint8)(unsafe.Pointer(b))
	d.ptrMap[uintptr(unsafe.Pointer(ptr))] = str
	return ptr
}

// Strs converts a variadic list of strings into a C-style string array and returns a pointer and a cleanup function.
func (d *Context) Strs(strs ...string) (cstrs **uint8, free func()) {
	d.ptrMutex.Lock()
	defer d.ptrMutex.Unlock()
	b := new(uint8)
	ptr := (**uint8)(unsafe.Pointer(&b))
	d.ptrMap[uintptr(unsafe.Pointer(ptr))] = strs[0]
	return ptr, func() {}
}

// TexImage2D defines a two-dimensional texture image in the current WebGL rendering context.
func (d *Context) TexImage2D(target uint32, level int32, internalformat int32, width int32, height int32, border int32, format uint32, xtype uint32, pixels unsafe.Pointer) {
	// Fallback RED+FLOAT to R32F
	if internalformat == 0x1903 && xtype == 0x1406 {
		internalformat = 0x822E // R32F
	}

	// Fallback DEPTH_COMPONENT+FLOAT to DEPTH_COMPONENT24
	if internalformat == 0x1902 && xtype == 0x1406 {
		internalformat = 0x81A6 // DEPTH_COMPONENT24
		format = 0x1902         // DEPTH_COMPONENT
		xtype = 0x1405          // UNSIGNED_INT
	}

	view, _ := d.resolveTextureView(pixels, xtype)
	d.fn_texImage2D.Invoke(target, level, internalformat, width, height, border, format, xtype, view)
}

// TexImage2DMultisample specifies storage for a 2D multisample texture.
func (d *Context) TexImage2DMultisample(target uint32, samples int32, internalformat uint32, width int32, height int32, fixedsamplelocations bool) {
	if target == 0x9100 { // TEXTURE_2D_MULTISAMPLE
		target = 0x0DE1 // TEXTURE_2D
	}

	format := uint32(0x1908) // RGBA
	xtype := uint32(0x1401)  // UNSIGNED_BYTE

	if internalformat == 0x881A {
		xtype = 0x1406 // FLOAT
	}

	d.fn_texImage2D.Invoke(target, 0, internalformat, width, height, 0, format, xtype, js.Null())

	// CRITICAL: WebGL defaults to NEAREST_MIPMAP_LINEAR for TEXTURE_2D.
	// Since we downgraded an MSAA texture (which doesn't have mipmaps) to TEXTURE_2D,
	// we MUST force NEAREST or LINEAR filtering to make the texture "mipmap complete".
	// Otherwise CheckFramebufferStatus will return FRAMEBUFFER_INCOMPLETE_ATTACHMENT.
	d.fn_texParameteri.Invoke(target, 0x2801 /* TEXTURE_MIN_FILTER */, 0x2600 /* NEAREST */)
	d.fn_texParameteri.Invoke(target, 0x2800 /* TEXTURE_MAG_FILTER */, 0x2600 /* NEAREST */)
	d.fn_texParameteri.Invoke(target, 0x2802 /* TEXTURE_WRAP_S */, 0x812F /* CLAMP_TO_EDGE */)
	d.fn_texParameteri.Invoke(target, 0x2803 /* TEXTURE_WRAP_T */, 0x812F /* CLAMP_TO_EDGE */)
}

// TexImage3D specifies a three-dimensional texture image for a target texture.
func (d *Context) TexImage3D(target uint32, level int32, internalformat int32, width int32, height int32, depth int32, border int32, format uint32, xtype uint32, pixels unsafe.Pointer) {
	view, _ := d.resolveTextureView(pixels, xtype)
	d.fn_texImage3D.Invoke(target, level, internalformat, width, height, depth, border, format, xtype, view)
}

// TexParameterf sets the float parameter for a specific texture target and property.
func (d *Context) TexParameterf(target uint32, pname uint32, param float32) {
	d.fn_texParameterf.Invoke(target, pname, param)
}

// TexParameterfv sets float parameters for a texture target, specified by target, pname, and the pointer params.
func (d *Context) TexParameterfv(target uint32, pname uint32, params *float32) {
	// WebGL2 does not support texParameterfv and TEXTURE_BORDER_COLOR natively.
	// CLAMP_TO_BORDER is already downgraded to CLAMP_TO_EDGE in TexParameteri.
}

// TexParameteri sets parameters for a texture object, specified by target, pname, and param values.
func (d *Context) TexParameteri(target uint32, pname uint32, param int32) {
	if param == 0x812D { // CLAMP_TO_BORDER
		param = 0x812F // CLAMP_TO_EDGE
	}
	d.fn_texParameteri.Invoke(target, pname, param)
}

// TexSubImage2D updates a portion of a 2D texture with new pixel data.
func (d *Context) TexSubImage2D(target uint32, level int32, xoffset int32, yoffset int32, width int32, height int32, format uint32, xtype uint32, pixels unsafe.Pointer) {
	view, ok := d.resolveTextureView(pixels, xtype)
	if !ok {
		return
	}
	d.fn_texSubImage2D.Invoke(target, level, xoffset, yoffset, width, height, format, xtype, view)
}

// TexSubImage3D updates a portion of a 3D texture with new pixel data for the specified level and offset coordinates.
func (d *Context) TexSubImage3D(target uint32, level int32, xoffset int32, yoffset int32, zoffset int32, width int32, height int32, depth int32, format uint32, xtype uint32, pixels unsafe.Pointer) {
	view, ok := d.resolveTextureView(pixels, xtype)
	if !ok {
		return
	}
	d.fn_texSubImage3D.Invoke(target, level, xoffset, yoffset, zoffset, width, height, depth, format, xtype, view)
}

// Uniform1f sets the value of a float uniform variable at the given location in the WebGL program context.
func (d *Context) Uniform1f(location int32, v0 float32) {
	if location == -1 {
		return
	}
	d.fn_uniform1f.Invoke(d.uniforms[location], v0)
}

// Uniform1i specifies the integer value of a uniform variable for the current shader program.
func (d *Context) Uniform1i(location int32, v0 int32) {
	if location == -1 {
		return
	}
	d.fn_uniform1i.Invoke(d.uniforms[location], v0)
}

// Uniform1iv sets the value of a uniform variable array in the active shader program as a slice of integers.
func (d *Context) Uniform1iv(location int32, count int32, value *int32) {
	if count <= 0 || location == -1 || value == nil {
		return
	}
	loc := d.uniforms[location]
	bytes := unsafe.Slice((*byte)(unsafe.Pointer(value)), int(count)*4)
	i32Arr := d.scratch.typedView(d, bytes, 0x1404)
	d.fn_uniform1iv.Invoke(loc, i32Arr)
}

// Uniform2f sets the values of a 2-component floating-point uniform variable for the current shader program.
func (d *Context) Uniform2f(location int32, v0 float32, v1 float32) {
	if location == -1 {
		return
	}
	d.fn_uniform2f.Invoke(d.uniforms[location], v0, v1)
}

// Uniform3f sets the values of a 3-component floating-point uniform variable for the current shader program.
func (d *Context) Uniform3f(location int32, v0 float32, v1 float32, v2 float32) {
	if location == -1 {
		return
	}
	d.fn_uniform3f.Invoke(d.uniforms[location], v0, v1, v2)
}

// Uniform4f sets the values of a 4-component floating-point uniform variable for the current shader program.
func (d *Context) Uniform4f(location int32, v0 float32, v1 float32, v2 float32, v3 float32) {
	if location == -1 {
		return
	}
	d.fn_uniform4f.Invoke(d.uniforms[location], v0, v1, v2, v3)
}

// UniformBlockBinding assigns a binding point to a uniform block within the specified program's shader.
func (d *Context) UniformBlockBinding(program uint32, uniformBlockIndex uint32, uniformBlockBinding uint32) {
	d.fn_uniformBlockBinding.Invoke(d.programs.Get(program), uniformBlockIndex, uniformBlockBinding)
}

// UniformMatrix4fv sets the value of a 4x4 floating-point matrix uniform variable in the current WebGL program.
// location specifies the location of the uniform variable.
// count specifies the number of matrices to be passed.
// transpose indicates whether the matrix should be transposed when transferred.
// value is a pointer to the first element of the matrix data.
func (d *Context) UniformMatrix4fv(location int32, count int32, transpose bool, value *float32) {
	if count <= 0 {
		return
	}
	if location == -1 {
		return
	}
	loc := d.uniforms[location]
	// Fast-path zero-allocation per matrici singole (la quasi totalità delle chiamate)
	if count == 1 {
		byteSlice := unsafe.Slice((*byte)(unsafe.Pointer(value)), 64)
		js.CopyBytesToJS(d.scratchMatrixBytes, byteSlice)
		d.fn_uniformMatrix4fv.Invoke(loc, transpose, d.scratchMatrixBuffer)
		return
	}
	// Fallback standard per array di matrici (es. animazioni scheletriche)
	bytes := unsafe.Slice((*byte)(unsafe.Pointer(value)), int(count)*16*4)
	f32Arr := d.scratch.typedView(d, bytes, 0x1406)
	d.fn_uniformMatrix4fv.Invoke(loc, transpose, f32Arr)
}

func (d *Context) Uniform3fv(location int32, count int32, value *float32) {
	if count <= 0 {
		return
	}
	if location == -1 {
		return
	}
	loc := d.uniforms[location]
	if count == 1 {
		byteSlice := unsafe.Slice((*byte)(unsafe.Pointer(value)), 12)
		js.CopyBytesToJS(d.scratch3fvBytes, byteSlice)
		d.fn_uniform3fv.Invoke(loc, d.scratch3fvBuffer)
		return
	}
	bytes := unsafe.Slice((*byte)(unsafe.Pointer(value)), int(count)*3*4)
	f32Arr := d.scratch.typedView(d, bytes, 0x1406)
	d.fn_uniform3fv.Invoke(loc, f32Arr)
}

// UseProgram sets the active shader program to the one specified by the given program ID.
func (d *Context) UseProgram(program uint32) {
	if d.currentProgram == program {
		return
	}
	d.currentProgram = program
	d.fn_useProgram.Invoke(d.programs.Get(program))
}

// DrawElements renders primitives from array data via an element index buffer.
func (d *Context) DrawElements(mode uint32, count int32, xtype uint32, indices unsafe.Pointer) {
	d.fn_drawElements.Invoke(mode, count, xtype, uintptr(indices))
}

// DrawElementsInstanced renders multiple instances of indexed primitives.
func (d *Context) DrawElementsInstanced(mode uint32, count int32, xtype uint32, indices unsafe.Pointer, instancecount int32) {
	d.fn_drawElementsInstanced.Invoke(mode, count, xtype, uintptr(indices), instancecount)
}

// VertexAttribPointer specifies the location and data format of the array of generic vertex attributes.
func (d *Context) VertexAttribPointer(index uint32, size int32, xtype uint32, normalized bool, stride int32, pointer unsafe.Pointer) {
	offset := uintptr(pointer)
	d.fn_vertexAttribPointer.Invoke(index, size, xtype, normalized, stride, offset)
}

// VertexAttribDivisor modifies the rate at which generic vertex attributes advance during instanced rendering.
func (d *Context) VertexAttribDivisor(index uint32, divisor uint32) {
	d.fn_vertexAttribDivisor.Invoke(index, divisor)
}

// Viewport sets the viewport dimensions and position using specified x, y, width, and height parameters.
func (d *Context) Viewport(x int32, y int32, width int32, height int32) {
	d.fn_viewport.Invoke(x, y, width, height)
}

// GenQueries generates `n` queries and stores the results in the provided slice, starting at the memory location of `queries`.
func (d *Context) GenQueries(n int32, queries *uint32) {
	arr := unsafe.Slice(queries, n)
	for i := int32(0); i < n; i++ {
		arr[i] = d.queries.Add(d.fn_createQuery.Invoke())
	}
}

// DeleteQueries removes the specified number of queries from the context using their identifiers.
func (d *Context) DeleteQueries(n int32, queries *uint32) {
	arr := unsafe.Slice(queries, n)
	for i := int32(0); i < n; i++ {
		d.fn_deleteQuery.Invoke(d.queries.Get(arr[i]))
		d.queries.Remove(arr[i])
	}
}

// BeginQuery starts measuring a query object target, associating it with the provided unique query ID.
func (d *Context) BeginQuery(target uint32, id uint32) {
	d.fn_beginQuery.Invoke(target, d.queries.Get(id))
}

// EndQuery signals the end of a query operation on the specified target.
func (d *Context) EndQuery(target uint32) {
	d.fn_endQuery.Invoke(target)
}

// GetQueryObjectuiv retrieves parameter data for a query object identified by `id`, specified by the parameter name `pname`.
func (d *Context) GetQueryObjectuiv(id uint32, pname uint32, params *uint32) {
	res := d.fn_getQueryParameter.Invoke(d.queries.Get(id), pname)
	if res.Type() == js.TypeBoolean {
		if res.Bool() {
			*params = 1
		} else {
			*params = 0
		}
	} else if res.Type() == js.TypeNumber {
		*params = uint32(res.Int())
	} else {
		*params = 0
	}
}

func (d *Context) ColorMask(r bool, g bool, b bool, a bool) {
	d.fn_colorMask.Invoke(r, g, b, a)
}

func (d *Context) GetQueryObjectiv(query uint32, pname uint32, params *int32) {
	fmt.Println("GetQueryObjectiv unimplemented")
}

func (d *Context) GetQueryObjectui64v(query uint32, pname uint32, params *uint64) {
	fmt.Println("GetQueryObjectui64v unimplemented")
}

func (s *jsScratchBuffer) ensure(d *Context, neededBytes int) {
	if neededBytes <= s.byteCap && !s.buf.IsUndefined() {
		return
	}
	newCap := s.byteCap * 2
	if newCap < neededBytes {
		newCap = neededBytes
	}
	if newCap < 4096 {
		newCap = 4096
	}
	// Align to 4 bytes so Int32Array / Uint32Array / Float32Array views are always valid.
	newCap = (newCap + 3) &^ 3
	buf := d.jsArrayBuffer.New(newCap)
	s.buf = buf
	s.u8 = d.jsUint8Array.New(buf)
	s.i8 = d.jsInt8Array.New(buf)
	s.i16 = d.jsInt16Array.New(buf)
	s.u16 = d.jsUint16Array.New(buf)
	s.i32 = d.jsInt32Array.New(buf)
	s.u32 = d.jsUint32Array.New(buf)
	s.f32 = d.jsFloat32Array.New(buf)
	s.byteCap = newCap
}

func (s *jsScratchBuffer) copyBytes(d *Context, bytes []byte) int {
	n := len(bytes)
	if n == 0 {
		return 0
	}
	s.ensure(d, n)
	js.CopyBytesToJS(s.u8, bytes)
	return n
}

func (s *jsScratchBuffer) typedView(d *Context, bytes []byte, xtype uint32) js.Value {
	n := s.copyBytes(d, bytes)
	if n == 0 {
		return js.Null()
	}
	switch xtype {
	case 0x1400: // BYTE
		return s.i8.Call("subarray", 0, n)
	case 0x1401: // UNSIGNED_BYTE
		return s.u8.Call("subarray", 0, n)
	case 0x1402: // SHORT
		return s.i16.Call("subarray", 0, n/2)
	case 0x1403: // UNSIGNED_SHORT
		return s.u16.Call("subarray", 0, n/2)
	case 0x1404: // INT
		return s.i32.Call("subarray", 0, n/4)
	case 0x1405: // UNSIGNED_INT
		return s.u32.Call("subarray", 0, n/4)
	case 0x1406: // FLOAT
		return s.f32.Call("subarray", 0, n/4)
	default:
		return s.u8.Call("subarray", 0, n)
	}
}

func (d *Context) resolveUploadBytes(size int, data unsafe.Pointer) []byte {
	d.ptrMutex.Lock()
	dataVal, ok := d.ptrMap[uintptr(data)]
	d.ptrMutex.Unlock()
	if ok && dataVal != nil {
		bytes := d.getSliceBytes(dataVal)
		if len(bytes) > size {
			bytes = bytes[:size]
		}
		return bytes
	}
	return unsafe.Slice((*byte)(data), size)
}

func (d *Context) resolveTextureView(pixels unsafe.Pointer, xtype uint32) (js.Value, bool) {
	if pixels == nil || uintptr(pixels) == 0 {
		return js.Null(), false
	}
	d.ptrMutex.Lock()
	dataVal, ok := d.ptrMap[uintptr(pixels)]
	d.ptrMutex.Unlock()
	if !ok || dataVal == nil {
		return js.Null(), false
	}
	bytes := d.getSliceBytes(dataVal)
	if len(bytes) == 0 {
		return js.Null(), false
	}
	return d.scratch.typedView(d, bytes, xtype), true
}
