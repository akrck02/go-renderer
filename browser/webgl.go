//go:build js && wasm

package browser

import (
	"syscall/js"
	"unsafe"

	"github.com/akrck02/go-renderer/gles"
)

// The WebGL2 parameters this file asks for.
const (
	compileStatus      = 0x8B81
	linkStatus         = 0x8B82
	maximumTextureSize = 0x0D33
)

// contextLostLog is what ShaderCompiled and ProgramLinked say for what was made over a lost
// context.
const contextLostLog = "the WebGL context is lost"

// WebGL implements gles.Functions over a canvas's WebGL2 context. JavaScript objects (shaders,
// buffers, textures, uniform locations) are kept in tables and handed to the renderers as
// numbers, which is what the gles handles are.
type WebGL struct {
	context  js.Value
	bound    map[string]js.Value // the context's methods, bound to it, by name (call)
	objects  map[uint32]js.Value
	next     uint32
	uniforms []js.Value

	// scratch is reused to copy bytes into JavaScript, so a frame does not allocate a new array
	// for every upload.
	scratch       js.Value
	scratchLength int
	matrix        js.Value // a Float32Array of 16
	matrixBytes   js.Value // the same memory, as bytes
	matrix3       js.Value // a Float32Array of 9
	matrix3Bytes  js.Value

	remake func() // what OnRestored was given, or nil
}

// WebGL returns the canvas's WebGL2 context as gles.Functions. antialias smooths the edges of 3D
// geometry; a flat interface does not need it (its shapes are smoothed by the atlas).
func (canvas *Canvas) WebGL(antialias bool) (*WebGL, error) {
	options := map[string]any{"antialias": antialias, "alpha": false, "depth": true, "premultipliedAlpha": false}
	context := canvas.element.Call("getContext", "webgl2", options)
	if context.IsNull() || context.IsUndefined() {
		return nil, WebGL2Missing
	}
	matrix := js.Global().Get("Float32Array").New(16)
	matrix3 := js.Global().Get("Float32Array").New(9)
	webgl := &WebGL{context: context, objects: map[uint32]js.Value{}, matrix: matrix,
		matrixBytes: js.Global().Get("Uint8Array").New(matrix.Get("buffer")), matrix3: matrix3,
		matrix3Bytes: js.Global().Get("Uint8Array").New(matrix3.Get("buffer"))}
	// A browser takes a context away (a GPU reset, a phone that put the tab aside, too many
	// contexts on a page) and gives it back only to a page that cancels the event.
	canvas.listen(canvas.element, "webglcontextlost", func(event js.Value) { event.Call("preventDefault") })
	canvas.listen(canvas.element, "webglcontextrestored", func(js.Value) { webgl.restored() })
	return webgl, nil
}

// OnRestored sets what makes the program's renderers again when the browser gives back a WebGL
// context it had taken away: every shader, buffer and texture made before is gone by then, so
// the renderers made over this WebGL draw nothing and must be replaced. It runs before the next
// frame. A program that sets nothing has its page reloaded instead, which draws again but starts
// over.
func (webgl *WebGL) OnRestored(remake func()) { webgl.remake = remake }

// restored forgets the objects of the context that was lost, then remakes the renderers, or
// reloads the page when nothing was set to.
func (webgl *WebGL) restored() {
	webgl.objects = map[uint32]js.Value{}
	webgl.uniforms = nil
	if webgl.remake == nil {
		js.Global().Get("location").Call("reload")
		return
	}
	defer finishRunOnPanic()
	webgl.remake()
}

// call calls one of the context's methods. Calling by name makes the browser decode the name
// and look the method up at every call, 565 ns under Node; a method bound once and invoked takes
// 187, and a frame of the sample island makes about 200 calls.
func (webgl *WebGL) call(name string, arguments ...any) js.Value {
	method, found := webgl.bound[name]
	if !found {
		if webgl.bound == nil {
			webgl.bound = map[string]js.Value{}
		}
		method = webgl.context.Get(name).Call("bind", webgl.context)
		webgl.bound[name] = method
	}
	return method.Invoke(arguments...)
}

func (webgl *WebGL) keep(object js.Value) uint32 {
	if object.IsNull() || object.IsUndefined() {
		return 0
	}
	webgl.next++
	webgl.objects[webgl.next] = object
	return webgl.next
}

// object returns what a handle names, or null for 0 (WebGL's way to unbind).
func (webgl *WebGL) object(handle uint32) js.Value {
	if handle == 0 {
		return js.Null()
	}
	return webgl.objects[handle]
}

// bytes copies data into a JavaScript Uint8Array of the same length.
func (webgl *WebGL) bytes(data []byte) js.Value {
	if len(data) > webgl.scratchLength {
		webgl.scratchLength = max(len(data), 2*webgl.scratchLength)
		webgl.scratch = js.Global().Get("Uint8Array").New(webgl.scratchLength)
	}
	if webgl.scratchLength == 0 {
		return js.Global().Get("Uint8Array").New(0)
	}
	view := webgl.scratch.Call("subarray", 0, len(data))
	js.CopyBytesToJS(view, data)
	return view
}

// CreateShader implements gles.Functions.
func (webgl *WebGL) CreateShader(stage gles.Enum) gles.Shader {
	return gles.Shader(webgl.keep(webgl.call("createShader", uint32(stage))))
}

// SetShaderSource implements gles.Functions. A lost context makes no shader or program (handle
// 0), and WebGL throws for a null one, so this and the calls on programs below do nothing with it.
func (webgl *WebGL) SetShaderSource(shader gles.Shader, source string) {
	if shader == 0 {
		return
	}
	webgl.call("shaderSource", webgl.object(uint32(shader)), source)
}

// CompileShader implements gles.Functions.
func (webgl *WebGL) CompileShader(shader gles.Shader) {
	if shader == 0 {
		return
	}
	webgl.call("compileShader", webgl.object(uint32(shader)))
}

// ShaderCompiled implements gles.Functions. Over a lost context no shader compiles (some browsers
// make none, others one that never compiles and has no log), so the renderer being made fails
// with gles.shader-not-compiled, saying the context is lost.
func (webgl *WebGL) ShaderCompiled(shader gles.Shader) (bool, string) {
	if shader == 0 || webgl.call("isContextLost").Truthy() {
		return false, contextLostLog
	}
	object := webgl.object(uint32(shader))
	if webgl.call("getShaderParameter", object, compileStatus).Truthy() {
		return true, ""
	}
	return false, webgl.call("getShaderInfoLog", object).String()
}

// DeleteShader implements gles.Functions.
func (webgl *WebGL) DeleteShader(shader gles.Shader) {
	webgl.call("deleteShader", webgl.object(uint32(shader)))
	delete(webgl.objects, uint32(shader))
}

// DeleteProgram implements gles.Functions.
func (webgl *WebGL) DeleteProgram(program gles.Program) {
	webgl.call("deleteProgram", webgl.object(uint32(program)))
	delete(webgl.objects, uint32(program))
}

// CreateProgram implements gles.Functions.
func (webgl *WebGL) CreateProgram() gles.Program {
	return gles.Program(webgl.keep(webgl.call("createProgram")))
}

// AttachShader implements gles.Functions.
func (webgl *WebGL) AttachShader(program gles.Program, shader gles.Shader) {
	if program == 0 || shader == 0 {
		return // made over a lost context, as SetShaderSource says
	}
	webgl.call("attachShader", webgl.object(uint32(program)), webgl.object(uint32(shader)))
}

// LinkProgram implements gles.Functions.
func (webgl *WebGL) LinkProgram(program gles.Program) {
	if program == 0 {
		return
	}
	webgl.call("linkProgram", webgl.object(uint32(program)))
}

// ProgramLinked implements gles.Functions. As ShaderCompiled, it says a program made or linked
// over a lost context did not link, so the renderer fails with gles.program-not-linked.
func (webgl *WebGL) ProgramLinked(program gles.Program) (bool, string) {
	if program == 0 || webgl.call("isContextLost").Truthy() {
		return false, contextLostLog
	}
	object := webgl.object(uint32(program))
	if webgl.call("getProgramParameter", object, linkStatus).Truthy() {
		return true, ""
	}
	return false, webgl.call("getProgramInfoLog", object).String()
}

// BindAttributeLocation implements gles.Functions.
func (webgl *WebGL) BindAttributeLocation(program gles.Program, index uint32, name string) {
	if program == 0 {
		return
	}
	webgl.call("bindAttribLocation", webgl.object(uint32(program)), index, name)
}

// UseProgram implements gles.Functions.
func (webgl *WebGL) UseProgram(program gles.Program) {
	webgl.call("useProgram", webgl.object(uint32(program)))
}

// UniformLocation implements gles.Functions.
func (webgl *WebGL) UniformLocation(program gles.Program, name string) gles.Uniform {
	location := webgl.call("getUniformLocation", webgl.object(uint32(program)), name)
	if location.IsNull() {
		return -1
	}
	webgl.uniforms = append(webgl.uniforms, location)
	return gles.Uniform(len(webgl.uniforms) - 1)
}

// uniform returns a location, or null for -1 (WebGL ignores values set at null).
func (webgl *WebGL) uniform(location gles.Uniform) js.Value {
	if location < 0 {
		return js.Null()
	}
	return webgl.uniforms[location]
}

// SetUniformInteger implements gles.Functions.
func (webgl *WebGL) SetUniformInteger(location gles.Uniform, value int32) {
	webgl.call("uniform1i", webgl.uniform(location), value)
}

// SetUniformFloat implements gles.Functions.
func (webgl *WebGL) SetUniformFloat(location gles.Uniform, value float32) {
	webgl.call("uniform1f", webgl.uniform(location), value)
}

// SetUniformTwoFloats implements gles.Functions.
func (webgl *WebGL) SetUniformTwoFloats(location gles.Uniform, first, second float32) {
	webgl.call("uniform2f", webgl.uniform(location), first, second)
}

// SetUniformThreeFloats implements gles.Functions.
func (webgl *WebGL) SetUniformThreeFloats(location gles.Uniform, first, second, third float32) {
	webgl.call("uniform3f", webgl.uniform(location), first, second, third)
}

// SetUniformFourFloats implements gles.Functions.
func (webgl *WebGL) SetUniformFourFloats(location gles.Uniform, first, second, third, fourth float32) {
	webgl.call("uniform4f", webgl.uniform(location), first, second, third, fourth)
}

// SetUniformMatrix3By3 implements gles.Functions.
func (webgl *WebGL) SetUniformMatrix3By3(location gles.Uniform, matrix [9]float32) {
	js.CopyBytesToJS(webgl.matrix3Bytes, unsafe.Slice((*byte)(unsafe.Pointer(&matrix[0])), 36))
	webgl.call("uniformMatrix3fv", webgl.uniform(location), false, webgl.matrix3)
}

// SetUniformMatrix4By4 implements gles.Functions.
func (webgl *WebGL) SetUniformMatrix4By4(location gles.Uniform, matrix [16]float32) {
	js.CopyBytesToJS(webgl.matrixBytes, unsafe.Slice((*byte)(unsafe.Pointer(&matrix[0])), 64))
	webgl.call("uniformMatrix4fv", webgl.uniform(location), false, webgl.matrix)
}

// CreateBuffer implements gles.Functions.
func (webgl *WebGL) CreateBuffer() gles.Buffer {
	return gles.Buffer(webgl.keep(webgl.call("createBuffer")))
}

// BindBuffer implements gles.Functions.
func (webgl *WebGL) BindBuffer(target gles.Enum, buffer gles.Buffer) {
	webgl.call("bindBuffer", uint32(target), webgl.object(uint32(buffer)))
}

// DeleteBuffer implements gles.Functions.
func (webgl *WebGL) DeleteBuffer(buffer gles.Buffer) {
	webgl.call("deleteBuffer", webgl.object(uint32(buffer)))
	delete(webgl.objects, uint32(buffer))
}

// SetBufferData implements gles.Functions.
func (webgl *WebGL) SetBufferData(target gles.Enum, data []byte, usage gles.Enum) {
	webgl.call("bufferData", uint32(target), webgl.bytes(data), uint32(usage))
}

// WebGL2 has vertex array objects, which the scene renderer binds a mesh with in one call.
var _ gles.VertexArrays = (*WebGL)(nil)

// CreateVertexArray implements gles.VertexArrays.
func (webgl *WebGL) CreateVertexArray() gles.VertexArray {
	return gles.VertexArray(webgl.keep(webgl.call("createVertexArray")))
}

// BindVertexArray implements gles.VertexArrays.
func (webgl *WebGL) BindVertexArray(array gles.VertexArray) {
	webgl.call("bindVertexArray", webgl.object(uint32(array)))
}

// DeleteVertexArray implements gles.VertexArrays.
func (webgl *WebGL) DeleteVertexArray(array gles.VertexArray) {
	webgl.call("deleteVertexArray", webgl.object(uint32(array)))
	delete(webgl.objects, uint32(array))
}

// EnableVertexAttribute implements gles.Functions.
func (webgl *WebGL) EnableVertexAttribute(index uint32) {
	webgl.call("enableVertexAttribArray", index)
}

// DisableVertexAttribute implements gles.Functions.
func (webgl *WebGL) DisableVertexAttribute(index uint32) {
	webgl.call("disableVertexAttribArray", index)
}

// DescribeVertexAttribute implements gles.Functions.
func (webgl *WebGL) DescribeVertexAttribute(index uint32, size int, kind gles.Enum, normalized bool, stride, offset int) {
	webgl.call("vertexAttribPointer", index, size, uint32(kind), normalized, stride, offset)
}

// CreateTexture implements gles.Functions.
func (webgl *WebGL) CreateTexture() gles.Texture {
	return gles.Texture(webgl.keep(webgl.call("createTexture")))
}

// SelectTextureUnit implements gles.Functions.
func (webgl *WebGL) SelectTextureUnit(unit gles.Enum) {
	webgl.call("activeTexture", uint32(unit))
}

// BindTexture implements gles.Functions.
func (webgl *WebGL) BindTexture(target gles.Enum, texture gles.Texture) {
	webgl.call("bindTexture", uint32(target), webgl.object(uint32(texture)))
}

// SetTextureParameter implements gles.Functions.
func (webgl *WebGL) SetTextureParameter(target, name gles.Enum, value int32) {
	webgl.call("texParameteri", uint32(target), uint32(name), value)
}

// SetPixelStorage implements gles.Functions.
func (webgl *WebGL) SetPixelStorage(name gles.Enum, value int32) {
	webgl.call("pixelStorei", uint32(name), value)
}

// GenerateMipmap implements gles.Functions.
func (webgl *WebGL) GenerateMipmap(target gles.Enum) {
	webgl.call("generateMipmap", uint32(target))
}

// SetTextureImage implements gles.Functions.
func (webgl *WebGL) SetTextureImage(target gles.Enum, level int, internalFormat gles.Enum, width, height int, format, kind gles.Enum, pixels []byte) {
	source := js.Null() // no pixels: an empty texture to draw into, which WebGL wants as null
	if pixels != nil {
		source = webgl.bytes(pixels)
	}
	webgl.call("texImage2D", uint32(target), level, uint32(internalFormat), width, height, 0,
		uint32(format), uint32(kind), source)
}

// CopyFramebufferToTexture implements gles.Functions.
func (webgl *WebGL) CopyFramebufferToTexture(target gles.Enum, level, xOffset, yOffset, x, y, width, height int) {
	webgl.call("copyTexSubImage2D", uint32(target), level, xOffset, yOffset, x, y, width, height)
}

// DeleteTexture implements gles.Functions.
func (webgl *WebGL) DeleteTexture(texture gles.Texture) {
	webgl.call("deleteTexture", webgl.object(uint32(texture)))
	delete(webgl.objects, uint32(texture))
}

// CreateFramebuffer implements gles.Functions.
func (webgl *WebGL) CreateFramebuffer() gles.Framebuffer {
	return gles.Framebuffer(webgl.keep(webgl.call("createFramebuffer")))
}

// BindFramebuffer implements gles.Functions.
func (webgl *WebGL) BindFramebuffer(target gles.Enum, framebuffer gles.Framebuffer) {
	webgl.call("bindFramebuffer", uint32(target), webgl.object(uint32(framebuffer)))
}

// AttachTextureToFramebuffer implements gles.Functions.
func (webgl *WebGL) AttachTextureToFramebuffer(target, attachment, textureTarget gles.Enum, texture gles.Texture, level int) {
	webgl.call("framebufferTexture2D", uint32(target), uint32(attachment), uint32(textureTarget),
		webgl.object(uint32(texture)), level)
}

// DeleteFramebuffer implements gles.Functions.
func (webgl *WebGL) DeleteFramebuffer(framebuffer gles.Framebuffer) {
	webgl.call("deleteFramebuffer", webgl.object(uint32(framebuffer)))
	delete(webgl.objects, uint32(framebuffer))
}

// ReplaceTexturePart implements gles.Functions.
func (webgl *WebGL) ReplaceTexturePart(target gles.Enum, level, x, y, width, height int, format, kind gles.Enum, pixels []byte) {
	webgl.call("texSubImage2D", uint32(target), level, x, y, width, height,
		uint32(format), uint32(kind), webgl.bytes(pixels))
}

// SetViewport implements gles.Functions.
func (webgl *WebGL) SetViewport(x, y, width, height int) {
	webgl.call("viewport", x, y, width, height)
}

// SetClearColor implements gles.Functions.
func (webgl *WebGL) SetClearColor(red, green, blue, alpha float32) {
	webgl.call("clearColor", red, green, blue, alpha)
}

// Clear implements gles.Functions.
func (webgl *WebGL) Clear(mask gles.Enum) { webgl.call("clear", uint32(mask)) }

// Enable implements gles.Functions.
func (webgl *WebGL) Enable(capability gles.Enum) { webgl.call("enable", uint32(capability)) }

// Disable implements gles.Functions.
func (webgl *WebGL) Disable(capability gles.Enum) { webgl.call("disable", uint32(capability)) }

// SetBlendFactors implements gles.Functions.
func (webgl *WebGL) SetBlendFactors(sourceColor, destinationColor, sourceAlpha, destinationAlpha gles.Enum) {
	webgl.call("blendFuncSeparate", uint32(sourceColor), uint32(destinationColor), uint32(sourceAlpha), uint32(destinationAlpha))
}

// SetDepthWrite implements gles.Functions.
func (webgl *WebGL) SetDepthWrite(write bool) { webgl.call("depthMask", write) }

// SetDepthFunction implements gles.Functions.
func (webgl *WebGL) SetDepthFunction(function gles.Enum) {
	webgl.call("depthFunc", uint32(function))
}

// DrawArrays implements gles.Functions.
func (webgl *WebGL) DrawArrays(mode gles.Enum, first, count int) {
	webgl.call("drawArrays", uint32(mode), first, count)
}

// DrawElements implements gles.Functions.
func (webgl *WebGL) DrawElements(mode gles.Enum, count int, kind gles.Enum, offset int) {
	webgl.call("drawElements", uint32(mode), count, uint32(kind), offset)
}

// Limits implements gles.Functions: the context's largest texture side, and 32-bit indices, which
// WebGL2 always reads.
func (webgl *WebGL) Limits() gles.Limits {
	return gles.Limits{LargestTextureSide: webgl.call("getParameter", maximumTextureSize).Int(), ReadsLargeIndices: true}
}
