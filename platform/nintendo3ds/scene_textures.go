//go:build nintendo3ds

package nintendo3ds

/*
#cgo CFLAGS: -Wno-ignored-attributes
#include <3ds.h>
#include <citro3d.h>
#include <stdlib.h>

// newSurfaceTexture makes a texture of a size and format (GPU_RGBA8, GPU_RGB565 or GPU_ETC1), or
// returns NULL when linear memory is full.
static C3D_Tex* newSurfaceTexture(int width, int height, int format) {
	C3D_Tex* texture = malloc(sizeof(C3D_Tex));
	if (texture == NULL) return NULL;
	if (!C3D_TexInit(texture, width, height, (GPU_TEXCOLOR)format)) {
		free(texture);
		return NULL;
	}
	return texture;
}

// fillSurfaceTexture uploads already tiled pixels and sets how the texture is read.
static void fillSurfaceTexture(C3D_Tex* texture, const void* tiled, int wrap, int sharp) {
	C3D_TexUpload(texture, tiled);
	C3D_TexFlush(texture);
	GPU_TEXTURE_FILTER_PARAM filter = sharp ? GPU_NEAREST : GPU_LINEAR;
	C3D_TexSetFilter(texture, filter, filter);
	GPU_TEXTURE_WRAP_PARAM wraps[3] = {GPU_REPEAT, GPU_CLAMP_TO_EDGE, GPU_MIRRORED_REPEAT};
	C3D_TexSetWrap(texture, wraps[wrap], wraps[wrap]);
}

static void freeSurfaceTexture(C3D_Tex* texture) {
	C3D_TexDelete(texture);
	free(texture);
}

// setTextureStage makes the first colour stage pass the vertex colour on (0), or multiply it by
// the texture (1): the light is baked into the colour, so a texture costs one read a pixel.
static void setTextureStage(C3D_Tex* texture) {
	C3D_TexEnv* environment = C3D_GetTexEnv(0);
	C3D_TexEnvInit(environment);
	if (texture == NULL) {
		C3D_TexEnvSrc(environment, C3D_Both, GPU_PRIMARY_COLOR, 0, 0);
		C3D_TexEnvFunc(environment, C3D_Both, GPU_REPLACE);
		return;
	}
	C3D_TexBind(0, texture);
	C3D_TexEnvSrc(environment, C3D_Both, GPU_PRIMARY_COLOR, GPU_TEXTURE0, 0);
	C3D_TexEnvFunc(environment, C3D_Both, GPU_MODULATE);
}
*/
import "C"

import (
	"unsafe"

	"github.com/akrck02/go-renderer/scene"
)

// citro3dFormats are the formats of scene.TextureFormat, in its order.
var citro3dFormats = [...]C.int{scene.RGBA8: C.GPU_RGBA8, scene.RGB565: C.GPU_RGB565, scene.ETC1: C.GPU_ETC1}

// textureStore keeps the scene's textures in linear memory, by picture and by how each is kept
// and sampled: one upload for any number of meshes, and again only after the picture changed. A
// picture drawn two ways (smooth on one mesh, sharp on another) is two textures, as on gles, so
// neither is made again for the other in every frame. Pictures are scaled to the sides the PICA200
// takes and encoded in Go, once, as they are uploaded. A texture no draw used for forgetAfter
// frames is let go of, as the meshes are: a scene that swaps its pictures would otherwise keep
// every one it ever showed.
type textureStore struct {
	byTexture map[textureKey]*surfaceTexture
	frame     int                       // the frame being drawn, the meshes' count (meshesOnGPU.frames)
	bound     *C.C3D_Tex                // what the first colour stage multiplies by; nil passes the colour on
	stageSet  bool                      // the stage was set since the eye began (the overlay changes it)
	encoded   []byte                    // reused by every upload: it only matters until it is copied
	retired   retiredMemory[*C.C3D_Tex] // textures replaced in the middle of a frame
}

// textureKey names a texture in linear memory: a picture, the format the texture asked for (kept
// in RGBA8 if it would lose its transparency), and how it is sampled.
type textureKey struct {
	picture uint64
	asked   scene.TextureFormat
	wrap    scene.Wrap
	sharp   bool
}

func keyOf(texture *scene.Texture) textureKey {
	return textureKey{picture: texture.Picture.ID(), asked: texture.Format, wrap: texture.Wrap, sharp: texture.Sharp}
}

// surfaceTexture is a picture in linear memory, which version of it, and the frame that last
// used it.
type surfaceTexture struct {
	texture  *C.C3D_Tex
	version  uint64
	lastUsed int
}

func newTextureStore() *textureStore {
	return &textureStore{byTexture: map[textureKey]*surfaceTexture{}, retired: retiredMemory[*C.C3D_Tex]{free: freeSurfaceTexture}}
}

// nextFrame starts a frame, frees the textures earlier frames retired, and every forgetAfter
// frames lets go of the textures not used since.
func (store *textureStore) nextFrame(frame int) {
	store.frame = frame
	store.retired.freeBefore(frameNumber)
	if frame%forgetAfter != 0 {
		return
	}
	stale := frame - forgetAfter
	for key, kept := range store.byTexture {
		if kept.lastUsed < stale {
			store.free(kept)
			delete(store.byTexture, key)
		}
	}
}

// free lets go of a texture's linear memory.
func (store *textureStore) free(kept *surfaceTexture) {
	if store.bound == kept.texture {
		store.stageSet = false // the stage must not keep reading memory let go of
	}
	freeSurfaceTexture(kept.texture)
}

// retire stops using a texture in the middle of a frame: a draw earlier in the frame may still read
// it, so it is freed in a later one.
func (store *textureStore) retire(kept *surfaceTexture) {
	if store.bound == kept.texture {
		store.stageSet = false
	}
	store.retired.retire(kept.texture, frameNumber)
}

// freeSurfaceTexture lets go of a texture's linear memory.
func freeSurfaceTexture(texture *C.C3D_Tex) { C.freeSurfaceTexture(texture) }

// releaseAll lets go of every texture the store holds or retired.
func (store *textureStore) releaseAll() {
	for key, kept := range store.byTexture {
		store.free(kept)
		delete(store.byTexture, key)
	}
	store.retired.freeAll()
}

// beginEye forgets the colour stage: prepareScene and the overlay set it between eyes.
func (store *textureStore) beginEye() { store.stageSet, store.bound = false, nil }

// useNone makes the next draws untextured.
func (store *textureStore) useNone() { store.setStage(nil) }

// use makes the next draws multiply their colour by a texture, uploading it first when new or
// changed. A texture linear memory has no room for draws untextured.
func (store *textureStore) use(texture *scene.Texture) {
	key := keyOf(texture)
	kept := store.byTexture[key]
	if kept == nil || kept.version != texture.Picture.Version() {
		kept = store.upload(texture, key, kept)
	}
	if kept == nil {
		store.setStage(nil)
		return
	}
	kept.lastUsed = store.frame
	store.setStage(kept.texture)
}

func (store *textureStore) setStage(texture *C.C3D_Tex) {
	if store.stageSet && store.bound == texture {
		return
	}
	C.setTextureStage(texture)
	store.stageSet, store.bound = true, texture
}

// upload scales, encodes and copies a texture to linear memory, in place of the one it had.
func (store *textureStore) upload(texture *scene.Texture, key textureKey, old *surfaceTexture) *surfaceTexture {
	if old != nil {
		store.retire(old)
		delete(store.byTexture, key)
	}
	format := formatToUse(texture)
	pixels := fittedPixels(texture.Picture.Pixels)
	width, height := pixels.Rect.Dx(), pixels.Rect.Dy()
	made := C.newSurfaceTexture(C.int(width), C.int(height), citro3dFormats[format])
	if made == nil {
		return nil
	}
	store.encoded = encodeTexture(store.encoded, pixels, format)
	wrap := texture.Wrap
	if wrap < scene.Repeat || wrap > scene.Mirror {
		wrap = scene.Repeat
	}
	C.fillSurfaceTexture(made, unsafe.Pointer(&store.encoded[0]), C.int(wrap), C.int(boolToInt(texture.Sharp)))
	kept := &surfaceTexture{texture: made, version: texture.Picture.Version()}
	store.byTexture[key] = kept
	return kept
}
