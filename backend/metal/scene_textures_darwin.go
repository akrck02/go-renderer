package metal

/*
#include "scene_darwin.h"
*/
import "C"

import (
	"image"
	"unsafe"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/internal/fitting"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
)

// surfaceTextureIndex is where the scene's fragment function reads a draw's texture.
const surfaceTextureIndex = 2

// uvBufferIndex is where the scene's vertex function reads a mesh's UVs.
const uvBufferIndex = 4

// textureStore keeps the scene's textures on the GPU, by picture: one upload for any number of
// meshes, and again only after the picture changed. How a texture is read (wrap, sharp) is the
// shader's choice of sampler, so it needs no upload. A picture longer than any Mac's GPU takes is
// shrunk to fit, as on OpenGL, and the program told once.
type textureStore struct {
	byPicture   map[uint64]*uploadedTexture
	placeholder unsafe.Pointer // a white pixel, bound when a draw has no texture: Metal wants one bound
	shrunk      *fitting.Pictures
	warned      bool // the program was told a picture was shrunk
}

// uploadedTexture is a picture on the GPU and the version of it that was uploaded.
type uploadedTexture struct {
	handle  unsafe.Pointer
	version uint64
}

func (renderer *SceneRenderer) prepareSurfaceTextures() {
	white := []byte{255, 255, 255, 255}
	renderer.textures = &textureStore{byPicture: map[uint64]*uploadedTexture{}, shrunk: fitting.NewPictures(largestTextureSide)}
	renderer.textures.placeholder = renderer.newTexture(C.sceneFormatRGBA8, 1, 1, false, false)
	C.sceneTextureWrite(renderer.textures.placeholder, 0, 1, 1, unsafe.Pointer(&white[0]), 4)
	renderer.placeholders.uvs = renderer.newBuffer([]float32{0, 0})
}

// surfaceTexture returns the texture a draw reads: its material's, uploaded when new or changed,
// or the placeholder.
func (renderer *SceneRenderer) surfaceTexture(material *scene.Material) unsafe.Pointer {
	if !sceneplan.IsTextured(material) {
		return renderer.textures.placeholder
	}
	picture := material.Texture.Picture
	uploaded := renderer.textures.byPicture[picture.Number()]
	if uploaded != nil && uploaded.version == picture.Version() {
		return uploaded.handle
	}
	return renderer.uploadTexture(material.Texture, uploaded)
}

// uploadTexture sends a texture's pixels to the GPU as they are (the shader turns them linear by
// the power 2.2, pictureColor, as on the desktop), with its smaller copies for smooth reading far away. A changed picture of another size
// gets a new texture. It runs only when a picture is new or changed.
func (renderer *SceneRenderer) uploadTexture(texture *scene.Texture, uploaded *uploadedTexture) unsafe.Pointer {
	picture := texture.Picture
	pixels := renderer.fitPicture(picture)
	width, height := pixels.Rect.Dx(), pixels.Rect.Dy() // smaller than the picture's when shrunk
	if uploaded != nil {
		C.sceneRelease(uploaded.handle)
	}
	uploaded = &uploadedTexture{handle: renderer.newTexture(C.sceneFormatRGBA8, width, height, false, true), version: picture.Version()}
	C.sceneTextureWrite(uploaded.handle, 0, C.int(width), C.int(height), unsafe.Pointer(&pixels.Pix[0]), C.long(pixels.Stride))
	C.sceneTextureGenerateMipmaps(renderer.device, uploaded.handle)
	renderer.textures.byPicture[picture.Number()] = uploaded
	return uploaded.handle
}

// fitPicture is a picture's pixels shrunk to the largest texture, when they are longer, which is
// told once through the overlay's painter; the pixels themselves otherwise.
func (renderer *SceneRenderer) fitPicture(picture *draw2d.Image) *image.NRGBA {
	pixels, shrunk := renderer.textures.shrunk.Fit(picture.Number(), picture.Version(), picture.Pixels)
	if shrunk && !renderer.textures.warned {
		renderer.textures.warned = true
		renderer.overlay.painter.Report(PictureShrunk)
	}
	return pixels
}

// meshUVs returns the buffer of a mesh's UVs for a draw with a material: made the first time the
// mesh is drawn textured (or uploaded with UVs), and the placeholder for an untextured draw.
func (renderer *SceneRenderer) meshUVs(mesh *scene.Mesh, buffers *metalMesh, material *scene.Material) unsafe.Pointer {
	if !sceneplan.IsTextured(material) {
		return renderer.placeholders.uvs
	}
	if buffers.uvs == nil {
		buffers.uvs = renderer.newBuffer(sceneplan.UVsToDraw(mesh, material))
	}
	return buffers.uvs
}
