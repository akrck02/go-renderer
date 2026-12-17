//go:build android

package android

/*
#include <GLES2/gl2.h>

static GLuint one_texture(void) { GLuint name = 0; glGenTextures(1, &name); return name; }

static GLuint one_framebuffer(void) { GLuint name = 0; glGenFramebuffers(1, &name); return name; }

static void delete_texture(GLuint name) { glDeleteTextures(1, &name); }

static void delete_framebuffer(GLuint name) { glDeleteFramebuffers(1, &name); }
*/
import "C"

import "github.com/akrck02/go-renderer/backend/gles"

// CreateTexture implements gles.Functions.
func (OpenGL) CreateTexture() gles.Texture { return gles.Texture(C.one_texture()) }

// SelectTextureUnit implements gles.Functions.
func (OpenGL) SelectTextureUnit(unit gles.Enum) { C.glActiveTexture(C.GLenum(unit)) }

// BindTexture implements gles.Functions.
func (OpenGL) BindTexture(target gles.Enum, texture gles.Texture) {
	C.glBindTexture(C.GLenum(target), C.GLuint(texture))
}

// SetTextureParameter implements gles.Functions.
func (OpenGL) SetTextureParameter(target, name gles.Enum, value int32) {
	C.glTexParameteri(C.GLenum(target), C.GLenum(name), C.GLint(value))
}

// SetPixelStorage implements gles.Functions.
func (OpenGL) SetPixelStorage(name gles.Enum, value int32) {
	C.glPixelStorei(C.GLenum(name), C.GLint(value))
}

// GenerateMipmap implements gles.Functions.
func (OpenGL) GenerateMipmap(target gles.Enum) {
	C.glGenerateMipmap(C.GLenum(target))
}

// SetTextureImage implements gles.Functions.
func (OpenGL) SetTextureImage(target gles.Enum, level int, internalFormat gles.Enum, width, height int, format, kind gles.Enum, pixels []byte) {
	C.glTexImage2D(C.GLenum(target), C.GLint(level), C.GLint(internalFormat), C.GLsizei(width), C.GLsizei(height), 0,
		C.GLenum(format), C.GLenum(kind), bytesOf(pixels))
}

// CopyFramebufferToTexture implements gles.Functions.
func (OpenGL) CopyFramebufferToTexture(target gles.Enum, level, xOffset, yOffset, x, y, width, height int) {
	C.glCopyTexSubImage2D(C.GLenum(target), C.GLint(level), C.GLint(xOffset), C.GLint(yOffset), C.GLint(x), C.GLint(y),
		C.GLsizei(width), C.GLsizei(height))
}

// DeleteTexture implements gles.Functions.
func (OpenGL) DeleteTexture(texture gles.Texture) { C.delete_texture(C.GLuint(texture)) }

// CreateFramebuffer implements gles.Functions.
func (OpenGL) CreateFramebuffer() gles.Framebuffer { return gles.Framebuffer(C.one_framebuffer()) }

// BindFramebuffer implements gles.Functions.
func (OpenGL) BindFramebuffer(target gles.Enum, framebuffer gles.Framebuffer) {
	C.glBindFramebuffer(C.GLenum(target), C.GLuint(framebuffer))
}

// AttachTextureToFramebuffer implements gles.Functions.
func (OpenGL) AttachTextureToFramebuffer(target, attachment, textureTarget gles.Enum, texture gles.Texture, level int) {
	C.glFramebufferTexture2D(C.GLenum(target), C.GLenum(attachment), C.GLenum(textureTarget), C.GLuint(texture), C.GLint(level))
}

// DeleteFramebuffer implements gles.Functions.
func (OpenGL) DeleteFramebuffer(framebuffer gles.Framebuffer) {
	C.delete_framebuffer(C.GLuint(framebuffer))
}

// ReplaceTexturePart implements gles.Functions.
func (OpenGL) ReplaceTexturePart(target gles.Enum, level, x, y, width, height int, format, kind gles.Enum, pixels []byte) {
	C.glTexSubImage2D(C.GLenum(target), C.GLint(level), C.GLint(x), C.GLint(y), C.GLsizei(width), C.GLsizei(height),
		C.GLenum(format), C.GLenum(kind), bytesOf(pixels))
}
