package opengl

import (
	"image"
	"log/slog"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/internal/fitting"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
)

// surfaceTextureUnit is the texture unit of the texture a draw lays over its surface.
const surfaceTextureUnit = 12

// textureStore keeps the scene's textures on the GPU (handles.Textures keeps the account of them),
// the white pixel bound when a draw has none, and the copies of pictures shrunk to fit the device.
type textureStore struct {
	textures    *handles.Textures[uint32]
	placeholder uint32 // a white pixel, bound when no texture is: drivers check every sampler
	largestSide int    // the device's largest texture side: a larger picture is shrunk to it
	// warn tells of the first picture shrunk, through log/slog's default logger as gles's
	// renderers do; tests listen instead.
	warn   func(problem error)
	warned bool
	// shrunk are the pictures shrunk to fit, by picture: one shrink a version.
	shrunk    map[uint64]shrunkPicture
	shrinks   int // pictures shrunk so far, which tests count
	uploads   int // pictures uploaded so far, which tests count
	samplings int // samplings set so far, which tests count
}

// shrunkPicture is a picture's pixels shrunk to fit the device, and which version of it.
type shrunkPicture struct {
	pixels  *image.NRGBA
	version uint64
}

// largestTextureSide asks the driver for the longest side a texture may have.
func largestTextureSide() int {
	var largestSide int32
	gl.GetIntegerv(gl.MAX_TEXTURE_SIZE, &largestSide)
	return int(largestSide)
}

// newTextureStore makes a store that shrinks a picture longer than largestSide on either side.
func newTextureStore(largestSide int) *textureStore {
	store := &textureStore{textures: handles.NewTextures(deleteTexture), largestSide: largestSide,
		warn: warnThroughLog, shrunk: map[uint64]shrunkPicture{}}
	gl.GenTextures(1, &store.placeholder)
	white := [4]uint8{255, 255, 255, 255}
	gl.BindTexture(gl.TEXTURE_2D, store.placeholder)
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, 1, 1, 0, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&white[0]))
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
	return store
}

func deleteTexture(handle uint32) { gl.DeleteTextures(1, &handle) }

func warnThroughLog(problem error) { slog.Warn(problem.Error()) }

// beginFrame deletes the textures and shrunk copies of the pictures the program let go of, and
// binds the placeholder: other passes may have used the unit since the last frame.
func (store *textureStore) beginFrame() {
	for _, picture := range store.textures.DeleteReleased() {
		delete(store.shrunk, picture)
	}
	gl.ActiveTexture(gl.TEXTURE0 + surfaceTextureUnit)
	gl.BindTexture(gl.TEXTURE_2D, store.placeholder)
	gl.ActiveTexture(gl.TEXTURE0)
	store.textures.ForgetBound()
}

// bind makes a material's texture the one draws read, uploading it first when new or changed.
func (store *textureStore) bind(material *scene.Material) {
	texture := material.Texture
	uploaded, current, bound := store.textures.Find(texture)
	if bound {
		return
	}
	gl.ActiveTexture(gl.TEXTURE0 + surfaceTextureUnit)
	defer gl.ActiveTexture(gl.TEXTURE0)
	if !current {
		uploaded = store.upload(texture, uploaded)
	}
	gl.BindTexture(gl.TEXTURE_2D, uploaded.Handle)
	store.textures.SetBound(texture)
}

// upload sends a texture's pixels and its sampling to the GPU, into the texture it had if any.
// bind calls it only when the texture is new or its picture changed, never in a frame that only
// draws.
func (store *textureStore) upload(texture *scene.Texture, uploaded *handles.Uploaded[uint32]) *handles.Uploaded[uint32] {
	if uploaded == nil {
		var handle uint32
		gl.GenTextures(1, &handle)
		uploaded = store.textures.Add(texture, handle)
	}
	gl.BindTexture(gl.TEXTURE_2D, uploaded.Handle)
	uploadPixels(store.fit(texture.Picture))
	store.uploads++
	setSampling(texture)
	store.samplings++
	uploaded.Version = texture.Picture.Version()
	return uploaded
}

// fit is a picture's pixels shrunk to the device's largest texture, when they are larger, which
// is told once; the pixels themselves otherwise. A version is shrunk once, for every sampling.
func (store *textureStore) fit(picture *draw2d.Image) *image.NRGBA {
	pixels, largest := picture.Pixels, store.largestSide
	if pixels.Rect.Dx() <= largest && pixels.Rect.Dy() <= largest {
		return pixels
	}
	if kept, found := store.shrunk[picture.Number()]; found && kept.version == picture.Version() {
		return kept.pixels
	}
	if !store.warned {
		store.warned = true
		store.warn(PictureShrunk)
	}
	shrunk := fitting.Shrink(pixels, largest)
	store.shrunk[picture.Number()] = shrunkPicture{pixels: shrunk, version: picture.Version()}
	store.shrinks++
	return shrunk
}

// uploadPixels fills the bound texture with a picture's pixels, and its smaller copies for smooth sampling
// far away. A picture's colours are as the screen shows them, as a PNG's are: they are kept as
// they are, and the shader turns them into linear light by the power 2.2 the frame's end undoes
// (pictureColor), so they come out as they went in. The GPU's sRGB decoding would follow another
// curve, and a dark picture would come out lighter than the same colour given as a material.
func uploadPixels(pixels *image.NRGBA) {
	width, height := pixels.Rect.Dx(), pixels.Rect.Dy()
	gl.PixelStorei(gl.UNPACK_ALIGNMENT, 1)
	gl.PixelStorei(gl.UNPACK_ROW_LENGTH, int32(pixels.Stride/bytesPerPixel))
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, int32(width), int32(height), 0, gl.RGBA, gl.UNSIGNED_BYTE, firstValue(pixels.Pix)) // empty for a 0 × 0 picture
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
