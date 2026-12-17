//go:build android

package android

/*
#include <GLES2/gl2.h>
#include <stdlib.h>

// shader_source sets one shader's source from a string of a known length.
static void shader_source(GLuint shader, const char *text, GLint length) {
	glShaderSource(shader, 1, &text, &length);
}

// shader_log and program_log read a shader's or a program's log into a buffer.
static void shader_log(GLuint shader, char *buffer, GLsizei size) { glGetShaderInfoLog(shader, size, NULL, buffer); }

static void program_log(GLuint program, char *buffer, GLsizei size) { glGetProgramInfoLog(program, size, NULL, buffer); }

static GLint shader_status(GLuint shader, GLenum which) { GLint value = 0; glGetShaderiv(shader, which, &value); return value; }

static GLint program_status(GLuint program, GLenum which) { GLint value = 0; glGetProgramiv(program, which, &value); return value; }

// matrix3 and matrix4 carry a uniform's matrix to C by value: the address of a Go array handed to
// C would move the array to the heap at every call, a few times a frame.
typedef struct { GLfloat values[9]; } matrix3;
typedef struct { GLfloat values[16]; } matrix4;

static void uniform_matrix3(GLint location, matrix3 matrix) { glUniformMatrix3fv(location, 1, GL_FALSE, matrix.values); }

static void uniform_matrix4(GLint location, matrix4 matrix) { glUniformMatrix4fv(location, 1, GL_FALSE, matrix.values); }
*/
import "C"

import (
	"unsafe"

	"github.com/akrck02/go-renderer/backend/gles"
)

// CreateShader implements gles.Functions.
func (OpenGL) CreateShader(stage gles.Enum) gles.Shader {
	return gles.Shader(C.glCreateShader(C.GLenum(stage)))
}

// SetShaderSource implements gles.Functions.
func (OpenGL) SetShaderSource(shader gles.Shader, source string) {
	text := C.CString(source)
	defer C.free(unsafe.Pointer(text))
	C.shader_source(C.GLuint(shader), text, C.GLint(len(source)))
}

// CompileShader implements gles.Functions.
func (OpenGL) CompileShader(shader gles.Shader) { C.glCompileShader(C.GLuint(shader)) }

// ShaderCompiled implements gles.Functions.
func (OpenGL) ShaderCompiled(shader gles.Shader) (bool, string) {
	if C.shader_status(C.GLuint(shader), C.GL_COMPILE_STATUS) != 0 {
		return true, ""
	}
	size := C.shader_status(C.GLuint(shader), C.GL_INFO_LOG_LENGTH)
	return false, readLog(int(size), func(buffer *C.char) { C.shader_log(C.GLuint(shader), buffer, C.GLsizei(size)) })
}

// DeleteShader implements gles.Functions.
func (OpenGL) DeleteShader(shader gles.Shader) { C.glDeleteShader(C.GLuint(shader)) }

// CreateProgram implements gles.Functions.
func (OpenGL) CreateProgram() gles.Program { return gles.Program(C.glCreateProgram()) }

// DeleteProgram implements gles.Functions.
func (OpenGL) DeleteProgram(program gles.Program) { C.glDeleteProgram(C.GLuint(program)) }

// AttachShader implements gles.Functions.
func (OpenGL) AttachShader(program gles.Program, shader gles.Shader) {
	C.glAttachShader(C.GLuint(program), C.GLuint(shader))
}

// LinkProgram implements gles.Functions.
func (OpenGL) LinkProgram(program gles.Program) { C.glLinkProgram(C.GLuint(program)) }

// ProgramLinked implements gles.Functions.
func (OpenGL) ProgramLinked(program gles.Program) (bool, string) {
	if C.program_status(C.GLuint(program), C.GL_LINK_STATUS) != 0 {
		return true, ""
	}
	size := C.program_status(C.GLuint(program), C.GL_INFO_LOG_LENGTH)
	return false, readLog(int(size), func(buffer *C.char) { C.program_log(C.GLuint(program), buffer, C.GLsizei(size)) })
}

// readLog reads a log of a given size through a function that fills a C buffer.
func readLog(size int, read func(buffer *C.char)) string {
	if size <= 0 {
		return "(no log)"
	}
	buffer := (*C.char)(C.malloc(C.size_t(size)))
	defer C.free(unsafe.Pointer(buffer))
	read(buffer)
	return C.GoString(buffer)
}

// BindAttributeLocation implements gles.Functions.
func (OpenGL) BindAttributeLocation(program gles.Program, index uint32, name string) {
	text := C.CString(name)
	defer C.free(unsafe.Pointer(text))
	C.glBindAttribLocation(C.GLuint(program), C.GLuint(index), text)
}

// UseProgram implements gles.Functions.
func (OpenGL) UseProgram(program gles.Program) { C.glUseProgram(C.GLuint(program)) }

// UniformLocation implements gles.Functions.
func (OpenGL) UniformLocation(program gles.Program, name string) gles.Uniform {
	text := C.CString(name)
	defer C.free(unsafe.Pointer(text))
	return gles.Uniform(C.glGetUniformLocation(C.GLuint(program), text))
}

// SetUniformInteger implements gles.Functions.
func (OpenGL) SetUniformInteger(location gles.Uniform, value int32) {
	C.glUniform1i(C.GLint(location), C.GLint(value))
}

// SetUniformFloat implements gles.Functions.
func (OpenGL) SetUniformFloat(location gles.Uniform, value float32) {
	C.glUniform1f(C.GLint(location), C.GLfloat(value))
}

// SetUniformTwoFloats implements gles.Functions.
func (OpenGL) SetUniformTwoFloats(location gles.Uniform, first, second float32) {
	C.glUniform2f(C.GLint(location), C.GLfloat(first), C.GLfloat(second))
}

// SetUniformThreeFloats implements gles.Functions.
func (OpenGL) SetUniformThreeFloats(location gles.Uniform, first, second, third float32) {
	C.glUniform3f(C.GLint(location), C.GLfloat(first), C.GLfloat(second), C.GLfloat(third))
}

// SetUniformFourFloats implements gles.Functions.
func (OpenGL) SetUniformFourFloats(location gles.Uniform, first, second, third, fourth float32) {
	C.glUniform4f(C.GLint(location), C.GLfloat(first), C.GLfloat(second), C.GLfloat(third), C.GLfloat(fourth))
}

// SetUniformMatrix3By3 implements gles.Functions.
func (OpenGL) SetUniformMatrix3By3(location gles.Uniform, matrix [9]float32) {
	C.uniform_matrix3(C.GLint(location), *(*C.matrix3)(unsafe.Pointer(&matrix)))
}

// SetUniformMatrix4By4 implements gles.Functions.
func (OpenGL) SetUniformMatrix4By4(location gles.Uniform, matrix [16]float32) {
	C.uniform_matrix4(C.GLint(location), *(*C.matrix4)(unsafe.Pointer(&matrix)))
}
