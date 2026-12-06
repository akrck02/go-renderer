package gles

import (
	"image"
	"weak"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/internal/fitting"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
)

// surfaceTextureUnit is the texture unit of the texture a draw lays over its surface.
const surfaceTextureUnit = 4

// textureStore keeps the scene's textures on the GPU, by picture and sampling: one upload for any
// number of meshes, and again only after the picture changed. OpenGL ES 2 keeps the sampling in
// the texture, so a picture drawn two ways (smooth on one mesh, sharp on another) is two textures,
// each sampled once: a frame that only draws sets nothing again. It binds a texture only when the
// draw before had another. It belongs to one renderer, so a graphics context made again (a
// phone's application back from the background) starts with an empty store.
type textureStore struct {
	functions Functions
	limits    Limits   // a picture larger than the device's largest texture is shrunk to fit
	notices   *notices // which says so, once
	// shrunk are the pictures shrunk to fit, by picture: one shrink a version, however many
	// samplings upload it
	shrunk     map[uint64]shrunkPicture
	shrinks    int // pictures shrunk so far, which tests count
	bySampling map[textureKey]*uploadedTexture
	bound      textureKey // the texture bound now; the zero key, none since the frame began
	uploads    int        // pictures uploaded so far, which tests count
	packed     []byte     // a picture's rows packed together, for pictures whose rows are not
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
	handle        Texture
	version       uint64
	width, height int // the size uploaded, smaller than the picture's when it was shrunk
}

// shrunkPicture is a picture's pixels shrunk to fit the device, and which version of it.
type shrunkPicture struct {
	pixels  *image.NRGBA
	version uint64
}

func newTextureStore(functions Functions, limits Limits, told *notices) *textureStore {
	return &textureStore{functions: functions, limits: limits, notices: told,
		bySampling: map[textureKey]*uploadedTexture{}, shrunk: map[uint64]shrunkPicture{},
		watched: map[uint64]bool{}, released: &handles.Released[uint64]{}}
}

// beginFrame deletes the textures of pictures the program let go of, and forgets what was bound:
// other passes may have used the unit since the last frame.
func (store *textureStore) beginFrame(program *program) {
	store.deleteReleased()
	program.setInteger("surfaceTexture", surfaceTextureUnit)
	store.bound = textureKey{}
}

// setTexture tells the scene program whether a draw is textured, and how; it binds the texture.
func (store *textureStore) setTexture(program *program, material *scene.Material) {
	if !sceneplan.IsTextured(material) {
		program.setInteger("textured", 0)
		return
	}
	store.bind(material.Texture)
	program.setInteger("textured", 1)
	placement := sceneplan.TexturePlacement(material)
	program.setVector4("texturePlacement", placement)
}

// bind makes a texture the one draws read, uploading it first when new or changed.
func (store *textureStore) bind(texture *scene.Texture) {
	key := keyOf(texture)
	uploaded := store.bySampling[key]
	current := uploaded != nil && uploaded.version == texture.Picture.Version()
	if current && store.bound == key {
		return
	}
	functions := store.functions
	functions.SelectTextureUnit(TextureUnit0 + surfaceTextureUnit)
	if !current {
		uploaded = store.upload(texture, uploaded)
	}
	functions.BindTexture(Texture2D, uploaded.handle)
	functions.SelectTextureUnit(TextureUnit0)
	store.bound = key
}

// upload sends a texture's pixels and its sampling to the GPU, into the texture it had if any.
// bind calls it only when the texture is new or its picture changed, never in a frame that only
// draws.
func (store *textureStore) upload(texture *scene.Texture, uploaded *uploadedTexture) *uploadedTexture {
	functions, picture := store.functions, texture.Picture
	if uploaded == nil {
		uploaded = &uploadedTexture{handle: functions.CreateTexture()}
		store.bySampling[keyOf(texture)] = uploaded
		store.watch(picture)
	}
	functions.BindTexture(Texture2D, uploaded.handle)
	pixels := store.fit(picture)
	uploaded.width, uploaded.height = pixels.Rect.Dx(), pixels.Rect.Dy()
	functions.SetPixelStorage(UnpackAlignment, 1)
	functions.SetTextureImage(Texture2D, 0, RGBA, uploaded.width, uploaded.height, RGBA, UnsignedByte, store.rows(pixels))
	store.uploads++
	setSampling(functions, texture, uploaded.width, uploaded.height)
	uploaded.version = picture.Version()
	return uploaded
}

// watch arranges for a picture's textures, and its shrunk copy, to be let go of once the program
// lets go of the picture: a material given a new picture every second (a video, a minimap) would
// otherwise fill the GPU with the old ones.
func (store *textureStore) watch(picture *draw2d.Image) {
	if store.watched[picture.ID()] {
		return
	}
	store.watched[picture.ID()] = true
	handles.ReleaseWhenCollected(picture, weak.Make(store.released), picture.ID())
}

// deleteReleased deletes the textures and shrunk copies of the pictures collected since the last
// frame.
func (store *textureStore) deleteReleased() {
	store.letGo = store.released.Take(store.letGo)
	for _, picture := range store.letGo {
		for key, uploaded := range store.bySampling {
			if key.picture == picture {
				store.functions.DeleteTexture(uploaded.handle)
				delete(store.bySampling, key)
			}
		}
		delete(store.shrunk, picture)
		delete(store.watched, picture)
	}
}

// deleteAll deletes every texture the store made, for Release.
func (store *textureStore) deleteAll() {
	for _, uploaded := range store.bySampling {
		store.functions.DeleteTexture(uploaded.handle)
	}
	clear(store.bySampling)
	clear(store.shrunk)
}

// fit is a picture's pixels shrunk to the device's largest texture, when they are larger, which
// is told once; the pixels themselves otherwise. A version is shrunk once, for every sampling.
func (store *textureStore) fit(picture *draw2d.Image) *image.NRGBA {
	pixels, largest := picture.Pixels, store.limits.LargestTextureSide
	if pixels.Rect.Dx() <= largest && pixels.Rect.Dy() <= largest {
		return pixels
	}
	if kept, found := store.shrunk[picture.ID()]; found && kept.version == picture.Version() {
		return kept.pixels
	}
	store.notices.reportOnce(PictureShrunk)
	shrunk := fitting.Shrink(pixels, largest)
	store.shrunk[picture.ID()] = shrunkPicture{pixels: shrunk, version: picture.Version()}
	store.shrinks++
	return shrunk
}

// rows are a picture's pixels, row after row with nothing between: OpenGL ES 2 cannot skip the
// rest of a longer row.
func (store *textureStore) rows(pixels *image.NRGBA) []byte {
	width, height := pixels.Rect.Dx(), pixels.Rect.Dy()
	if pixels.Stride == 4*width {
		return pixels.Pix[:4*width*height]
	}
	store.packed = store.packed[:0]
	for row := range height {
		start := row * pixels.Stride
		store.packed = append(store.packed, pixels.Pix[start:start+4*width]...)
	}
	return store.packed
}

// setSmoothSampling makes the bound 2D texture blend between its texels and stop at its edges:
// the sampling of every picture drawn whole, at about its size.
func setSmoothSampling(functions Functions) {
	functions.SetTextureParameter(Texture2D, TextureMinFilter, int32(Linear))
	functions.SetTextureParameter(Texture2D, TextureMagFilter, int32(Linear))
	functions.SetTextureParameter(Texture2D, TextureWrapS, int32(ClampToEdge))
	functions.SetTextureParameter(Texture2D, TextureWrapT, int32(ClampToEdge))
}

// glesWraps are the wrapping modes of scene.Wrap, in its order.
var glesWraps = [...]Enum{scene.Repeat: Repeat, scene.Clamp: ClampToEdge, scene.Mirror: MirroredRepeat}

// setSampling sets how the bound texture, of width × height texels, is read, as the texture
// asks. OpenGL ES 2 repeats and makes smaller copies of a picture only when its sides are powers
// of two: any other picture is clamped at its edges and read without them. The sides are the
// uploaded ones: a picture shrunk to fit may no longer have the sides it had.
func setSampling(functions Functions, texture *scene.Texture, width, height int) {
	wrap := glesWraps[scene.Repeat]
	if int(texture.Wrap) < len(glesWraps) {
		wrap = glesWraps[texture.Wrap]
	}
	powersOfTwo := isPowerOfTwo(width) && isPowerOfTwo(height)
	if !powersOfTwo {
		wrap = ClampToEdge
	}
	functions.SetTextureParameter(Texture2D, TextureWrapS, int32(wrap))
	functions.SetTextureParameter(Texture2D, TextureWrapT, int32(wrap))
	minifying, magnifying := LinearMipmapLinear, Linear
	switch {
	case texture.Sharp:
		minifying, magnifying = Nearest, Nearest
	case !powersOfTwo:
		minifying = Linear
	default:
		functions.GenerateMipmap(Texture2D)
	}
	functions.SetTextureParameter(Texture2D, TextureMinFilter, int32(minifying))
	functions.SetTextureParameter(Texture2D, TextureMagFilter, int32(magnifying))
}

func isPowerOfTwo(side int) bool { return side > 0 && side&(side-1) == 0 }
