package opengl

import (
	"weak"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
)

// surfaceTextureUnit is the texture unit of the texture a draw lays over its surface.
const surfaceTextureUnit = 12

// textureStore keeps the scene's textures on the GPU, by picture and sampling: one upload for any
// number of meshes, and again only after the picture changed. A picture drawn two ways (smooth on
// one mesh, sharp on another) is two textures, each sampled once, so a frame that only draws sets
// nothing again. It binds a texture only when the draw before had another.
type textureStore struct {
	bySampling  map[textureKey]*uploadedTexture
	placeholder uint32     // a white pixel, bound when no texture is: drivers check every sampler
	bound       textureKey // the texture bound now; the zero key, the placeholder
	uploads     int        // pictures uploaded so far, which tests count
	samplings   int        // samplings set so far, which tests count
	// watched are the pictures with textures here, whose collection released tells; letGo is
	// the slice their IDs are taken into, reused
	watched  map[uint64]bool
	released *handles.Released[uint64]
	letGo    []uint64
}

// textureKey names a texture on the GPU: a picture, and how it is sampled.
type textureKey struct {
	picture uint64
	wrap    scene.Wrap
	sharp   bool
}

// keyOf is the key of the texture a scene texture is drawn with.
func keyOf(texture *scene.Texture) textureKey {
	return textureKey{picture: texture.Picture.ID(), wrap: texture.Wrap, sharp: texture.Sharp}
}

// uploadedTexture is a picture on the GPU, sampled one way, and which version of it.
type uploadedTexture struct {
	handle  uint32
	version uint64
}

func newTextureStore() *textureStore {
	store := &textureStore{bySampling: map[textureKey]*uploadedTexture{}, watched: map[uint64]bool{},
		released: &handles.Released[uint64]{}}
	gl.GenTextures(1, &store.placeholder)
	white := [4]uint8{255, 255, 255, 255}
	gl.BindTexture(gl.TEXTURE_2D, store.placeholder)
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, 1, 1, 0, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&white[0]))
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
	return store
}

// beginFrame deletes the textures of pictures the program let go of, and binds the placeholder:
// other passes may have used the unit since the last frame.
func (store *textureStore) beginFrame(program *shaderProgram) {
	store.deleteReleased()
	program.setInteger("surfaceTexture", surfaceTextureUnit)
	gl.ActiveTexture(gl.TEXTURE0 + surfaceTextureUnit)
	gl.BindTexture(gl.TEXTURE_2D, store.placeholder)
	gl.ActiveTexture(gl.TEXTURE0)
	store.bound = textureKey{}
}

// bind makes a material's texture the one draws read, uploading it first when new or changed.
func (store *textureStore) bind(material *scene.Material) {
	texture := material.Texture
	key := keyOf(texture)
	uploaded := store.bySampling[key]
	current := uploaded != nil && uploaded.version == texture.Picture.Version()
	if current && store.bound == key {
		return
	}
	gl.ActiveTexture(gl.TEXTURE0 + surfaceTextureUnit)
	defer gl.ActiveTexture(gl.TEXTURE0)
	if !current {
		uploaded = store.upload(texture, uploaded)
	}
	gl.BindTexture(gl.TEXTURE_2D, uploaded.handle)
	store.bound = key
}

// upload sends a texture's pixels and its sampling to the GPU, into the texture it had if any.
// bind calls it only when the texture is new or its picture changed, never in a frame that only
// draws.
func (store *textureStore) upload(texture *scene.Texture, uploaded *uploadedTexture) *uploadedTexture {
	picture := texture.Picture
	if uploaded == nil {
		uploaded = &uploadedTexture{}
		gl.GenTextures(1, &uploaded.handle)
		store.bySampling[keyOf(texture)] = uploaded
		store.watch(picture)
	}
	gl.BindTexture(gl.TEXTURE_2D, uploaded.handle)
	uploadPixels(picture)
	store.uploads++
	setSampling(texture)
	store.samplings++
	uploaded.version = picture.Version()
	return uploaded
}

// watch arranges for a picture's textures to be deleted once the program lets go of the picture: a
// material given a new picture every second (a video, a minimap) would otherwise fill the GPU
// with the old ones.
func (store *textureStore) watch(picture *draw2d.Image) {
	if store.watched[picture.ID()] {
		return
	}
	store.watched[picture.ID()] = true
	handles.ReleaseWhenCollected(picture, weak.Make(store.released), picture.ID())
}

// deleteReleased deletes the textures of the pictures collected since the last frame.
func (store *textureStore) deleteReleased() {
	store.letGo = store.released.Take(store.letGo)
	for _, picture := range store.letGo {
		for key, uploaded := range store.bySampling {
			if key.picture == picture {
				gl.DeleteTextures(1, &uploaded.handle)
				delete(store.bySampling, key)
			}
		}
		delete(store.watched, picture)
	}
}

// uploadPixels fills the bound texture with a picture, and its smaller copies for smooth sampling
// far away. A picture's colours are as the screen shows them, as a PNG's are: they are kept as
// they are, and the shader turns them into linear light by the power 2.2 the frame's end undoes
// (pictureColor), so they come out as they went in. The GPU's sRGB decoding would follow another
// curve, and a dark picture would come out lighter than the same colour given as a material.
func uploadPixels(picture *draw2d.Image) {
	width, height := picture.Size()
	pixels := picture.Pixels
	gl.PixelStorei(gl.UNPACK_ALIGNMENT, 1)
	gl.PixelStorei(gl.UNPACK_ROW_LENGTH, int32(pixels.Stride/bytesPerPixel))
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, int32(width), int32(height), 0, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(pixels.Pix))
	gl.PixelStorei(gl.UNPACK_ROW_LENGTH, 0)
	gl.GenerateMipmap(gl.TEXTURE_2D)
}

// setSmoothSampling makes the bound 2D texture blend between its texels and stop at its edges:
// the sampling of every picture drawn whole, at about its size.
func setSmoothSampling() {
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)
}

// openglWraps are the wrapping modes of scene.Wrap, in its order.
var openglWraps = [...]int32{scene.Repeat: gl.REPEAT, scene.Clamp: gl.CLAMP_TO_EDGE, scene.Mirror: gl.MIRRORED_REPEAT}

// setSampling sets how the bound texture is read: wrapped as the texture says, and smooth (blended
// between pixels and between its smaller copies) or sharp (the nearest pixel).
func setSampling(texture *scene.Texture) {
	wrap := openglWraps[scene.Repeat]
	if int(texture.Wrap) < len(openglWraps) {
		wrap = openglWraps[texture.Wrap]
	}
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, wrap)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, wrap)
	minifying, magnifying := int32(gl.LINEAR_MIPMAP_LINEAR), int32(gl.LINEAR)
	if texture.Sharp {
		minifying, magnifying = gl.NEAREST_MIPMAP_NEAREST, gl.NEAREST
	}
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, minifying)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, magnifying)
}

// setTexture tells the scene program whether a draw is textured, and how; it binds the texture.
func (store *textureStore) setTexture(program *shaderProgram, material *scene.Material) {
	if !sceneplan.IsTextured(material) {
		program.setInteger("textured", 0)
		return
	}
	store.bind(material)
	program.setInteger("textured", 1)
	program.setVector4("texturePlacement", sceneplan.TexturePlacement(material))
}
