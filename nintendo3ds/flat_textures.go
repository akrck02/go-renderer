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

import (
	"strconv"
	"unsafe"

	"github.com/akrck02/go-renderer/failure"
)

// uploadPictures sends the pictures' colours to the GPU when pictures were added or changed,
// tiled. Pictures larger than the chip's largest texture are not drawn.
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
	if size > largestTexture {
		if !renderer.picturesTooLarge {
			renderer.painter.Report(failure.Wrap(PicturesTooLarge, strconv.Itoa(size)+" pixels a side", nil).Error())
			renderer.picturesTooLarge = true
		}
		pictures.Uploaded()
		return
	}
	if renderer.pictures == nil || renderer.picturesSize != size {
		if renderer.pictures != nil {
			C.freeTexture(renderer.pictures)
		}
		renderer.pictures = C.newPicturesTexture(C.int(size))
		renderer.picturesSize = size
		if renderer.pictures == nil {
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
	if size > largestTexture {
		if !renderer.tooLarge {
			renderer.painter.Report(failure.Wrap(AtlasTooLarge, strconv.Itoa(size)+" pixels a side", nil).Error())
			renderer.tooLarge = true
		}
		return renderer.texture != nil // draw with what the texture still has
	}
	if renderer.texture == nil || renderer.textureSize != size {
		if renderer.texture != nil {
			C.freeTexture(renderer.texture)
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
