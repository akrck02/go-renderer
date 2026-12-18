//go:build js && wasm

package browser

import (
	"syscall/js"

	"github.com/akrck02/go-renderer/backend/gles"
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
// reloads the page when nothing was set to. A renderer from before can still be asked to draw (a
// remake that failed keeps it), so its handles must still mean something, and nothing: the
// object handles go on counting, so its own find no object, and its uniform places are kept as
// null, which WebGL ignores, rather than emptied. It then draws nothing, at no cost to a frame,
// until a remake gives a renderer of the new context.
func (webgl *WebGL) restored() {
	webgl.objects = map[uint32]js.Value{}
	for index := range webgl.uniforms {
		webgl.uniforms[index] = js.Null()
	}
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
	if len(data) == 0 {
		return js.Global().Get("Uint8Array").New(0)
	}
	webgl.copyToScratch(data)
	return webgl.scratch.Call("subarray", 0, len(data))
}

// copyToScratch copies data to the start of the scratch array, made larger first if it is too
// small.
func (webgl *WebGL) copyToScratch(data []byte) {
	if len(data) > webgl.scratchLength {
		webgl.scratchLength = max(len(data), 2*webgl.scratchLength)
		webgl.scratch = js.Global().Get("Uint8Array").New(webgl.scratchLength)
	}
	js.CopyBytesToJS(webgl.scratch, data)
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

// SetBufferData implements gles.Functions. The bytes go in the scratch array itself, and WebGL2's
// bufferData reads the first len(data) of them (its source offset and length): a view of the right
// length (subarray) would be a new JavaScript object, and a js.Value allocated, at every upload,
// which the 2D overlay makes in every frame. A length of 0 means "the whole array" to WebGL, so
// nothing is sent as an empty array of its own.
func (webgl *WebGL) SetBufferData(target gles.Enum, data []byte, usage gles.Enum) {
	if len(data) == 0 {
		webgl.call("bufferData", uint32(target), webgl.bytes(data), uint32(usage))
		return
	}
	webgl.copyToScratch(data)
	webgl.call("bufferData", uint32(target), webgl.scratch, uint32(usage), 0, len(data))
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

// Limits implements gles.Functions: the context's largest texture side, and 32-bit indices,
// half-float textures and pictures of any sides, which WebGL2 always reads.
func (webgl *WebGL) Limits() gles.Limits {
	return gles.Limits{LargestTextureSide: webgl.call("getParameter", maximumTextureSize).Int(), ReadsLargeIndices: true,
		ReadsHalfFloatTextures: true, SamplesAnySides: true}
}
