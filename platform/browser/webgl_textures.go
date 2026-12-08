//go:build js && wasm

package browser

import (
	"syscall/js"

	"github.com/akrck02/go-renderer/backend/gles"
)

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
