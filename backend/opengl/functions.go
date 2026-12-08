package opengl

import (
	"strings"
	"unsafe"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/backend/gles"
)

// desktopFunctions is gles.Functions over the desktop's OpenGL 4.1 core profile, so the overlay
// that gles draws for browsers and phones is drawn on the desktop too, from the same code. Like
// browser.WebGL and android.GL, it is where the context is known, so it bridges the two
// differences between OpenGL ES 2 and a core profile:
//
//   - The shaders are GLSL ES 1.00; a core profile reads GLSL 4.10, so each source is translated
//     as it is given (desktopShaderSource).
//   - A core profile draws nothing without a vertex array object, and OpenGL ES 2 has none. The
//     adapter keeps one, which holds the vertex attributes gles switches on as OpenGL ES 2 keeps
//     them in the context, and binds it with every program: the scene binds its own in between.
//
// The atlas is a LUMINANCE texture in gles, which a core profile no longer has; it is sent as RED,
// the only channel the shader reads.
type desktopFunctions struct {
	vertexArray uint32
	stages      map[gles.Shader]gles.Enum // each shader's stage, which its source is translated for
	// staging holds a matrix on its way to OpenGL: a pointer to a value on the stack would move
	// the value to the heap at every call, as cgo's arguments must.
	staging [16]float32
}

// newDesktopFunctions makes the adapter in the current OpenGL context.
func newDesktopFunctions() *desktopFunctions {
	functions := &desktopFunctions{stages: map[gles.Shader]gles.Enum{}}
	gl.GenVertexArrays(1, &functions.vertexArray)
	return functions
}

// The GLSL ES 1.00 words a core profile spells otherwise, and the fragment shader's output, which
// GLSL ES 1.00 calls gl_FragColor and GLSL 4.10 has the shader declare.
const (
	versionES      = "#version 100"
	versionDesktop = "#version 410 core"
	fragmentOutput = "fragmentColor"
)

// desktopShaderSource translates a GLSL ES 1.00 shader of a stage to GLSL 4.10. Precision
// qualifiers stay: GLSL 4.10 reads and ignores them.
func desktopShaderSource(source string, stage gles.Enum) string {
	header := versionDesktop
	varying := "out"
	if stage == gles.FragmentShader {
		header += "\nout vec4 " + fragmentOutput + ";"
		varying = "in"
	}
	words := strings.NewReplacer(
		versionES, header,
		"attribute ", "in ",
		"varying ", varying+" ",
		"texture2D(", "texture(",
		"gl_FragColor", fragmentOutput,
	)
	return words.Replace(source)
}

// desktopFormat is the core profile's name for a pixel format: LUMINANCE is RED.
func desktopFormat(format gles.Enum) uint32 {
	if format == gles.Luminance {
		return gl.RED
	}
	return uint32(format)
}

// desktopInternalFormat is the sized format a core profile stores a texture in.
func desktopInternalFormat(format gles.Enum) int32 {
	if format == gles.Luminance {
		return gl.R8
	}
	return int32(format)
}

// bytesAt is where a slice's bytes start, for OpenGL; nil for none.
func bytesAt(data []byte) unsafe.Pointer {
	if len(data) == 0 {
		return nil
	}
	return unsafe.Pointer(&data[0])
}

func (functions *desktopFunctions) CreateShader(stage gles.Enum) gles.Shader {
	shader := gles.Shader(gl.CreateShader(uint32(stage)))
	functions.stages[shader] = stage
	return shader
}

func (functions *desktopFunctions) SetShaderSource(shader gles.Shader, source string) {
	text, free := gl.Strs(desktopShaderSource(source, functions.stages[shader]) + "\x00")
	defer free()
	gl.ShaderSource(uint32(shader), 1, text, nil)
}

func (functions *desktopFunctions) CompileShader(shader gles.Shader) {
	gl.CompileShader(uint32(shader))
}

func (functions *desktopFunctions) ShaderCompiled(shader gles.Shader) (bool, string) {
	var status, length int32
	gl.GetShaderiv(uint32(shader), gl.COMPILE_STATUS, &status)
	if status == gl.TRUE {
		return true, ""
	}
	gl.GetShaderiv(uint32(shader), gl.INFO_LOG_LENGTH, &length)
	log := make([]byte, length+1)
	gl.GetShaderInfoLog(uint32(shader), length, nil, &log[0])
	return false, gl.GoStr(&log[0])
}

func (functions *desktopFunctions) DeleteShader(shader gles.Shader) {
	delete(functions.stages, shader)
	gl.DeleteShader(uint32(shader))
}

func (functions *desktopFunctions) CreateProgram() gles.Program {
	return gles.Program(gl.CreateProgram())
}

func (functions *desktopFunctions) DeleteProgram(program gles.Program) {
	gl.DeleteProgram(uint32(program))
}

func (functions *desktopFunctions) AttachShader(program gles.Program, shader gles.Shader) {
	gl.AttachShader(uint32(program), uint32(shader))
}

func (functions *desktopFunctions) LinkProgram(program gles.Program) {
	gl.LinkProgram(uint32(program))
}

func (functions *desktopFunctions) ProgramLinked(program gles.Program) (bool, string) {
	var status, length int32
	gl.GetProgramiv(uint32(program), gl.LINK_STATUS, &status)
	if status == gl.TRUE {
		return true, ""
	}
	gl.GetProgramiv(uint32(program), gl.INFO_LOG_LENGTH, &length)
	log := make([]byte, length+1)
	gl.GetProgramInfoLog(uint32(program), length, nil, &log[0])
	return false, gl.GoStr(&log[0])
}

func (functions *desktopFunctions) BindAttributeLocation(program gles.Program, index uint32, name string) {
	gl.BindAttribLocation(uint32(program), index, gl.Str(name+"\x00"))
}

// UseProgram also binds the adapter's vertex array: the scene's passes bind theirs, and gles
// describes its vertices after choosing its program.
func (functions *desktopFunctions) UseProgram(program gles.Program) {
	gl.BindVertexArray(functions.vertexArray)
	gl.UseProgram(uint32(program))
}

func (functions *desktopFunctions) UniformLocation(program gles.Program, name string) gles.Uniform {
	return gles.Uniform(gl.GetUniformLocation(uint32(program), gl.Str(name+"\x00")))
}

func (functions *desktopFunctions) SetUniformInteger(location gles.Uniform, value int32) {
	gl.Uniform1i(int32(location), value)
}

func (functions *desktopFunctions) SetUniformFloat(location gles.Uniform, value float32) {
	gl.Uniform1f(int32(location), value)
}

func (functions *desktopFunctions) SetUniformTwoFloats(location gles.Uniform, first, second float32) {
	gl.Uniform2f(int32(location), first, second)
}

func (functions *desktopFunctions) SetUniformThreeFloats(location gles.Uniform, first, second, third float32) {
	gl.Uniform3f(int32(location), first, second, third)
}

func (functions *desktopFunctions) SetUniformFourFloats(location gles.Uniform, first, second, third, fourth float32) {
	gl.Uniform4f(int32(location), first, second, third, fourth)
}

func (functions *desktopFunctions) SetUniformMatrix3By3(location gles.Uniform, matrix [9]float32) {
	copy(functions.staging[:], matrix[:])
	gl.UniformMatrix3fv(int32(location), 1, false, &functions.staging[0])
}

func (functions *desktopFunctions) SetUniformMatrix4By4(location gles.Uniform, matrix [16]float32) {
	functions.staging = matrix
	gl.UniformMatrix4fv(int32(location), 1, false, &functions.staging[0])
}

func (functions *desktopFunctions) CreateBuffer() gles.Buffer {
	var buffer uint32
	gl.GenBuffers(1, &buffer)
	return gles.Buffer(buffer)
}

func (functions *desktopFunctions) BindBuffer(target gles.Enum, buffer gles.Buffer) {
	gl.BindBuffer(uint32(target), uint32(buffer))
}

func (functions *desktopFunctions) SetBufferData(target gles.Enum, data []byte, usage gles.Enum) {
	gl.BufferData(uint32(target), len(data), bytesAt(data), uint32(usage))
}

func (functions *desktopFunctions) EnableVertexAttribute(index uint32) {
	gl.EnableVertexAttribArray(index)
}

func (functions *desktopFunctions) DisableVertexAttribute(index uint32) {
	gl.DisableVertexAttribArray(index)
}

func (functions *desktopFunctions) DescribeVertexAttribute(index uint32, size int, kind gles.Enum, normalized bool, stride, offset int) {
	gl.VertexAttribPointerWithOffset(index, int32(size), uint32(kind), normalized, int32(stride), uintptr(offset))
}

func (functions *desktopFunctions) CreateTexture() gles.Texture {
	var texture uint32
	gl.GenTextures(1, &texture)
	return gles.Texture(texture)
}

func (functions *desktopFunctions) SelectTextureUnit(unit gles.Enum) {
	gl.ActiveTexture(uint32(unit))
}

func (functions *desktopFunctions) BindTexture(target gles.Enum, texture gles.Texture) {
	gl.BindTexture(uint32(target), uint32(texture))
}

func (functions *desktopFunctions) SetTextureParameter(target, name gles.Enum, value int32) {
	gl.TexParameteri(uint32(target), uint32(name), value)
}

func (functions *desktopFunctions) SetPixelStorage(name gles.Enum, value int32) {
	gl.PixelStorei(uint32(name), value)
}

func (functions *desktopFunctions) SetTextureImage(target gles.Enum, level int, internalFormat gles.Enum, width, height int, format, kind gles.Enum, pixels []byte) {
	gl.TexImage2D(uint32(target), int32(level), desktopInternalFormat(internalFormat), int32(width), int32(height), 0,
		desktopFormat(format), uint32(kind), bytesAt(pixels))
}

func (functions *desktopFunctions) GenerateMipmap(target gles.Enum) {
	gl.GenerateMipmap(uint32(target))
}

func (functions *desktopFunctions) ReplaceTexturePart(target gles.Enum, level, x, y, width, height int, format, kind gles.Enum, pixels []byte) {
	gl.TexSubImage2D(uint32(target), int32(level), int32(x), int32(y), int32(width), int32(height),
		desktopFormat(format), uint32(kind), bytesAt(pixels))
}

func (functions *desktopFunctions) CopyFramebufferToTexture(target gles.Enum, level, xOffset, yOffset, x, y, width, height int) {
	gl.CopyTexSubImage2D(uint32(target), int32(level), int32(xOffset), int32(yOffset), int32(x), int32(y), int32(width), int32(height))
}

func (functions *desktopFunctions) DeleteBuffer(buffer gles.Buffer) {
	handle := uint32(buffer)
	gl.DeleteBuffers(1, &handle)
}

func (functions *desktopFunctions) DeleteTexture(texture gles.Texture) {
	handle := uint32(texture)
	gl.DeleteTextures(1, &handle)
}

func (functions *desktopFunctions) CreateFramebuffer() gles.Framebuffer {
	var framebuffer uint32
	gl.GenFramebuffers(1, &framebuffer)
	return gles.Framebuffer(framebuffer)
}

func (functions *desktopFunctions) BindFramebuffer(target gles.Enum, framebuffer gles.Framebuffer) {
	gl.BindFramebuffer(uint32(target), uint32(framebuffer))
}

func (functions *desktopFunctions) AttachTextureToFramebuffer(target, attachment, textureTarget gles.Enum, texture gles.Texture, level int) {
	gl.FramebufferTexture2D(uint32(target), uint32(attachment), uint32(textureTarget), uint32(texture), int32(level))
}

func (functions *desktopFunctions) DeleteFramebuffer(framebuffer gles.Framebuffer) {
	handle := uint32(framebuffer)
	gl.DeleteFramebuffers(1, &handle)
}

func (functions *desktopFunctions) SetViewport(x, y, width, height int) {
	gl.Viewport(int32(x), int32(y), int32(width), int32(height))
}

func (functions *desktopFunctions) SetClearColor(red, green, blue, alpha float32) {
	gl.ClearColor(red, green, blue, alpha)
}

func (functions *desktopFunctions) Clear(mask gles.Enum) { gl.Clear(uint32(mask)) }

func (functions *desktopFunctions) Enable(capability gles.Enum) { gl.Enable(uint32(capability)) }

func (functions *desktopFunctions) Disable(capability gles.Enum) { gl.Disable(uint32(capability)) }

func (functions *desktopFunctions) SetBlendFactors(sourceColor, destinationColor, sourceAlpha, destinationAlpha gles.Enum) {
	gl.BlendFuncSeparate(uint32(sourceColor), uint32(destinationColor), uint32(sourceAlpha), uint32(destinationAlpha))
}

func (functions *desktopFunctions) SetDepthWrite(write bool) { gl.DepthMask(write) }

func (functions *desktopFunctions) SetDepthFunction(function gles.Enum) {
	gl.DepthFunc(uint32(function))
}

func (functions *desktopFunctions) DrawArrays(mode gles.Enum, first, count int) {
	gl.DrawArrays(uint32(mode), int32(first), int32(count))
}

func (functions *desktopFunctions) DrawElements(mode gles.Enum, count int, kind gles.Enum, offset int) {
	gl.DrawElementsWithOffset(uint32(mode), int32(count), uint32(kind), uintptr(offset))
}

// Limits reads the largest texture side from the driver; desktop OpenGL always reads 32-bit
// indices.
func (functions *desktopFunctions) Limits() gles.Limits {
	var largestSide int32
	gl.GetIntegerv(gl.MAX_TEXTURE_SIZE, &largestSide)
	return gles.Limits{LargestTextureSide: int(largestSide), ReadsLargeIndices: true}
}
