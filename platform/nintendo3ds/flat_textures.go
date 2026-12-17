//go:build nintendo3ds

package nintendo3ds

/*
#cgo CFLAGS: -Wno-ignored-attributes
#include <3ds.h>
#include <citro3d.h>
#include <stdlib.h>

// newCoverageTexture makes a square texture of one byte per pixel (alpha), filtered linearly.
static C3D_Tex* newCoverageTexture(int size) {
	C3D_Tex* texture = malloc(sizeof(C3D_Tex));
	if (texture == NULL) return NULL;
	if (!C3D_TexInit(texture, size, size, GPU_A8)) {
		free(texture);
		return NULL;
	}
	C3D_TexSetFilter(texture, GPU_LINEAR, GPU_LINEAR);
	C3D_TexSetWrap(texture, GPU_CLAMP_TO_EDGE, GPU_CLAMP_TO_EDGE);
	return texture;
}

static void freeTexture(C3D_Tex* texture) {
	C3D_TexDelete(texture);
	free(texture);
}

// uploadTexture copies tiled pixels into the texture and flushes the processor's cache, so the
// GPU reads the new pixels and not what linear memory held before.
static void uploadTexture(C3D_Tex* texture, const void* tiled) {
	C3D_TexUpload(texture, tiled);
	C3D_TexFlush(texture);
}

// newPicturesTexture makes a square texture of straight RGBA pixels, filtered linearly.
static C3D_Tex* newPicturesTexture(int size) {
	C3D_Tex* texture = malloc(sizeof(C3D_Tex));
	if (texture == NULL) return NULL;
	if (!C3D_TexInit(texture, size, size, GPU_RGBA8)) {
		free(texture);
		return NULL;
	}
	C3D_TexSetFilter(texture, GPU_LINEAR, GPU_LINEAR);
	C3D_TexSetWrap(texture, GPU_CLAMP_TO_EDGE, GPU_CLAMP_TO_EDGE);
	return texture;
}
*/
import "C"

import "unsafe"

// uploadPictures sends the pictures' colours to the GPU when pictures were added or changed,
// tiled. The painter keeps the pictures within the chip's largest texture (newFlatPainter), and
// tells the program itself (overlay.atlas-full) of a picture that finds no room there; a texture
// the GPU's memory has no room for is told once (FlatUnpainted), and tried for again next frame.
func (renderer *FlatRenderer) uploadPictures() {
	pictures := renderer.painter.Pictures()
	size := pictures.Size()
	if size == 0 {
		return // no picture drawn yet
	}
	whole, areas := pictures.Pending()
	if !whole && len(areas) == 0 && size == renderer.picturesSize {
		return
	}
	if renderer.pictures == nil || renderer.picturesSize != size {
		if renderer.pictures != nil {
			released.retire(retiredTexture{renderer.pictures})
		}
		renderer.pictures = C.newPicturesTexture(C.int(size))
		renderer.picturesSize = size
		if renderer.pictures == nil {
			renderer.unpainted.tell(renderer.painter, FlatUnpainted)
			return
		}
	}
	// The whole atlas, even for a few changed areas: tiling scatters an area's rows over the
	// texture. Pictures change seldom; a video would want only its tiles.
	renderer.tiledPictures = tileRGBAForPICA(renderer.tiledPictures, pictures.Image.Pix, size)
	C.uploadTexture(renderer.pictures, unsafe.Pointer(&renderer.tiledPictures[0]))
	pictures.Uploaded()
}

// uploadAtlas sends the atlas to the GPU when glyphs, icons or corners were added to it, tiled the
// way the PICA200 reads textures. It answers whether there is an atlas to draw with.
func (renderer *FlatRenderer) uploadAtlas() bool {
	atlas := renderer.painter.Atlas()
	if atlas.Version == renderer.atlasVersion {
		return renderer.texture != nil
	}
	size := atlas.Size()
	if renderer.texture == nil || renderer.textureSize != size {
		if renderer.texture != nil {
			released.retire(retiredTexture{renderer.texture})
		}
		renderer.texture = C.newCoverageTexture(C.int(size))
		renderer.textureSize = size
		if renderer.texture == nil {
			return false
		}
	}
	renderer.tiled = tileForPICA(renderer.tiled, atlas.Image.Pix, size)
	C.uploadTexture(renderer.texture, unsafe.Pointer(&renderer.tiled[0]))
	renderer.atlasVersion = atlas.Version
	return true
}

// Release lets go of everything the renderer made in the GPU's memory: its shader, the atlas's and
// the pictures' textures, the 2D lights' textures and each list's corners, for a program that
// makes another renderer and goes on (a menu, then a game). It may be called anywhere, inside a
// frame or between frames: the memory is let go of at the next BeginFrame, once the GPU has
// finished the frames that read it (see releasing). The renderer must not paint again; releasing
// it again does nothing. The rectangles' indices, which every flat renderer shares, are kept.
func (renderer *FlatRenderer) Release() {
	if !renderer.isReleased {
		renderer.isReleased = true
		released.add(renderer)
	}
}

// freeTexture lets go of a texture and its linear memory, a flat renderer's or a scene's.
func freeTexture(texture *C.C3D_Tex) { C.freeTexture(texture) }

// retiredTexture is a texture a renderer stopped using in the middle of a frame (see retiring).
type retiredTexture struct{ texture *C.C3D_Tex }

func (retired retiredTexture) free() { freeTexture(retired.texture) }

// releaseOutsideFrame deletes the 2D lights' render target, which citro3d deletes only outside a
// frame, after waiting for the GPU.
func (renderer *FlatRenderer) releaseOutsideFrame() {
	renderer.lights.releaseTarget()
}

// releaseAfterTheGPU lets go of the rest, once the GPU has finished reading it.
func (renderer *FlatRenderer) releaseAfterTheGPU() {
	renderer.shader.Free()
	if renderer.texture != nil {
		C.freeTexture(renderer.texture)
	}
	if renderer.pictures != nil {
		C.freeTexture(renderer.pictures)
	}
	renderer.texture, renderer.pictures = nil, nil
	renderer.lights.releaseTextures()
	for index := range renderer.lists {
		freeLinearMemory(renderer.lists[index].memory.data)
		freeLinearMemory(renderer.lists[index].lightMemory.data)
	}
	renderer.lists = nil
}
