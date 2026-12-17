//go:build android

package android

/*
#include <GLES2/gl2.h>
#include <stdlib.h>

static GLuint one_buffer(void) { GLuint name = 0; glGenBuffers(1, &name); return name; }
static void delete_buffer(GLuint name) { glDeleteBuffers(1, &name); }

// OpenGL ES takes offsets into the bound buffer as pointers: C makes them, not Go.
static void attribute_layout(GLuint index, GLint size, GLenum kind, GLboolean normalized, GLsizei stride, GLintptr offset) {
	glVertexAttribPointer(index, size, kind, normalized, stride, (const void *)offset);
}
static GLint largest_texture_side(void) { GLint side = 0; glGetIntegerv(GL_MAX_TEXTURE_SIZE, &side); return side; }
static void draw_elements(GLenum mode, GLsizei count, GLenum kind, GLintptr offset) {
	glDrawElements(mode, count, kind, (const void *)offset);
}
*/
import "C"

import (
	"unsafe"

	"github.com/akrck02/go-renderer/backend/gles"
)

// OpenGL is OpenGL ES 2, called directly on the drawing thread, for go-renderer's gles renderers.
// Use it only from that thread, inside the function Run or RunHeadset calls.
type OpenGL struct{}

// CreateBuffer implements gles.Functions.
func (OpenGL) CreateBuffer() gles.Buffer { return gles.Buffer(C.one_buffer()) }

// BindBuffer implements gles.Functions.
func (OpenGL) BindBuffer(target gles.Enum, buffer gles.Buffer) {
	C.glBindBuffer(C.GLenum(target), C.GLuint(buffer))
}

// SetBufferData implements gles.Functions.
func (OpenGL) SetBufferData(target gles.Enum, data []byte, usage gles.Enum) {
	C.glBufferData(C.GLenum(target), C.GLsizeiptr(len(data)), bytesOf(data), C.GLenum(usage))
}

// bytesOf points C at a slice's bytes, for the length of a call; nil for an empty slice.
func bytesOf(data []byte) unsafe.Pointer {
	if len(data) == 0 {
		return nil
	}
	return unsafe.Pointer(&data[0])
}

// EnableVertexAttribute implements gles.Functions.
func (OpenGL) EnableVertexAttribute(index uint32) { C.glEnableVertexAttribArray(C.GLuint(index)) }

// DisableVertexAttribute implements gles.Functions.
func (OpenGL) DisableVertexAttribute(index uint32) { C.glDisableVertexAttribArray(C.GLuint(index)) }

// DescribeVertexAttribute implements gles.Functions.
func (OpenGL) DescribeVertexAttribute(index uint32, size int, kind gles.Enum, normalized bool, stride, offset int) {
	flag := C.GLboolean(C.GL_FALSE)
	if normalized {
		flag = C.GL_TRUE
	}
	C.attribute_layout(C.GLuint(index), C.GLint(size), C.GLenum(kind), flag, C.GLsizei(stride), C.GLintptr(offset))
}

// DeleteBuffer implements gles.Functions.
func (OpenGL) DeleteBuffer(buffer gles.Buffer) { C.delete_buffer(C.GLuint(buffer)) }

// SetViewport implements gles.Functions.
func (OpenGL) SetViewport(x, y, width, height int) {
	C.glViewport(C.GLint(x), C.GLint(y), C.GLsizei(width), C.GLsizei(height))
}

// SetClearColor implements gles.Functions.
func (OpenGL) SetClearColor(red, green, blue, alpha float32) {
	C.glClearColor(C.GLfloat(red), C.GLfloat(green), C.GLfloat(blue), C.GLfloat(alpha))
}

// Clear implements gles.Functions.
func (OpenGL) Clear(mask gles.Enum) { C.glClear(C.GLbitfield(mask)) }

// Enable implements gles.Functions.
func (OpenGL) Enable(capability gles.Enum) { C.glEnable(C.GLenum(capability)) }

// Disable implements gles.Functions.
func (OpenGL) Disable(capability gles.Enum) { C.glDisable(C.GLenum(capability)) }

// SetBlendFactors implements gles.Functions.
func (OpenGL) SetBlendFactors(sourceColor, destinationColor, sourceAlpha, destinationAlpha gles.Enum) {
	C.glBlendFuncSeparate(C.GLenum(sourceColor), C.GLenum(destinationColor), C.GLenum(sourceAlpha), C.GLenum(destinationAlpha))
}

// SetDepthWrite implements gles.Functions.
func (OpenGL) SetDepthWrite(write bool) {
	flag := C.GLboolean(C.GL_FALSE)
	if write {
		flag = C.GL_TRUE
	}
	C.glDepthMask(flag)
}

// SetDepthFunction implements gles.Functions.
func (OpenGL) SetDepthFunction(function gles.Enum) { C.glDepthFunc(C.GLenum(function)) }

// DrawArrays implements gles.Functions.
func (OpenGL) DrawArrays(mode gles.Enum, first, count int) {
	C.glDrawArrays(C.GLenum(mode), C.GLint(first), C.GLsizei(count))
}

// DrawElements implements gles.Functions.
func (OpenGL) DrawElements(mode gles.Enum, count int, kind gles.Enum, offset int) {
	C.draw_elements(C.GLenum(mode), C.GLsizei(count), C.GLenum(kind), C.GLintptr(offset))
}

// Limits implements gles.Functions: it asks the current context each time, so a renderer made
// again after the context was lost and remade reads the new context's limits.
func (OpenGL) Limits() gles.Limits {
	return gles.LimitsOfOpenGLES(int(C.largest_texture_side()), glString(C.GL_VERSION), glString(C.GL_EXTENSIONS))
}

// glString is one of the context's strings, or "" when it gives none.
func glString(name C.GLenum) string {
	text := C.glGetString(name)
	if text == nil {
		return ""
	}
	return C.GoString((*C.char)(unsafe.Pointer(text)))
}

// description names the OpenGL ES version and the GPU, as the driver gives them.
func description() string {
	return glString(C.GL_VERSION) + " · " + glString(C.GL_RENDERER)
}
