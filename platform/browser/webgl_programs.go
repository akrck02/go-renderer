//go:build js && wasm

package browser

import (
	"syscall/js"
	"unsafe"

	"github.com/akrck02/go-renderer/backend/gles"
)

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
