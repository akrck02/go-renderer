package handles

import (
	"weak"

	"github.com/akrck02/go-renderer/scene"
)

// Textures keeps one renderer's textures of the scene's pictures, by picture and sampling: one
// upload for any number of meshes, and again only after the picture changed. A picture drawn two
// ways (smooth on one mesh, sharp on another) is two textures, each sampled once, so a frame that
// only draws sets nothing again. It knows which texture is bound, so a draw binds one only when
// the draw before had another, and deletes the textures of the pictures the program let go of.
// The backend makes, fills and binds the textures in its graphics context; Textures keeps the
// account, the same for every backend.
type Textures[Handle any] struct {
	deleteTexture func(Handle)
	bySampling    map[textureKey]*Uploaded[Handle]
	bound         textureKey // the texture bound now; the zero key, none since ForgetBound
	// watched are the pictures with textures here, whose collection released tells; letGo is
	// the slice their IDs are taken into, reused
	watched  map[uint64]bool
	released *Released[uint64]
	letGo    []uint64
}

// textureKey names a texture on the GPU: a picture, and how it is sampled.
type textureKey struct {
	picture uint64
	wrap    scene.Wrap
	sharp   bool
}

func keyOf(texture *scene.Texture) textureKey {
	return textureKey{picture: texture.Picture.Number(), wrap: texture.Wrap, sharp: texture.Sharp}
}

// Uploaded is a picture on the GPU, sampled one way, and the version of the picture it holds,
// which the backend sets after each upload.
type Uploaded[Handle any] struct {
	Handle  Handle
	Version uint64
}

// NewTextures keeps textures that deleteTexture deletes, in the renderer's graphics context.
func NewTextures[Handle any](deleteTexture func(Handle)) *Textures[Handle] {
	return &Textures[Handle]{deleteTexture: deleteTexture, bySampling: map[textureKey]*Uploaded[Handle]{},
		watched: map[uint64]bool{}, released: &Released[uint64]{}}
}

// Find is the texture a scene texture is drawn with (nil the first time), whether it holds the
// picture's current version, and whether it is the one bound now: a draw with a current texture
// that is bound has nothing to do.
func (textures *Textures[Handle]) Find(texture *scene.Texture) (uploaded *Uploaded[Handle], current, bound bool) {
	key := keyOf(texture)
	uploaded = textures.bySampling[key]
	current = uploaded != nil && uploaded.Version == texture.Picture.Version()
	return uploaded, current, current && textures.bound == key
}

// Add keeps handle, a texture the backend made, as the one a scene texture is drawn with, and
// arranges for it to be deleted once the program lets go of the picture: a material given a new
// picture every second (a video, a minimap) would otherwise fill the GPU with the old ones.
func (textures *Textures[Handle]) Add(texture *scene.Texture, handle Handle) *Uploaded[Handle] {
	uploaded := &Uploaded[Handle]{Handle: handle}
	textures.bySampling[keyOf(texture)] = uploaded
	picture := texture.Picture
	if !textures.watched[picture.Number()] {
		textures.watched[picture.Number()] = true
		ReleaseWhenCollected(picture, weak.Make(textures.released), picture.Number())
	}
	return uploaded
}

// SetBound tells that the backend bound the texture a scene texture is drawn with.
func (textures *Textures[Handle]) SetBound(texture *scene.Texture) {
	textures.bound = keyOf(texture)
}

// ForgetBound tells that no texture of these may be bound now: at the start of a frame, as other
// passes may have used the texture unit since the last.
func (textures *Textures[Handle]) ForgetBound() {
	textures.bound = textureKey{}
}

// DeleteReleased deletes the textures of the pictures collected since it last ran, and returns
// those pictures' IDs, for what else the backend keeps of them; the slice is reused at the next
// call. A renderer calls it once a frame, on its own thread.
func (textures *Textures[Handle]) DeleteReleased() []uint64 {
	textures.letGo = textures.released.Take(textures.letGo)
	for _, picture := range textures.letGo {
		for key, uploaded := range textures.bySampling {
			if key.picture == picture {
				textures.deleteTexture(uploaded.Handle)
				delete(textures.bySampling, key)
			}
		}
		delete(textures.watched, picture)
	}
	return textures.letGo
}

// DeleteAll deletes every texture kept, for a renderer's Release. It also lets go of the release
// queue, as Made.DeleteAll does: a released renderer the program still holds takes nothing from it.
func (textures *Textures[Handle]) DeleteAll() {
	for _, uploaded := range textures.bySampling {
		textures.deleteTexture(uploaded.Handle)
	}
	clear(textures.bySampling)
	clear(textures.watched)
	textures.released = &Released[uint64]{}
	textures.bound = textureKey{}
}

// Len is how many textures are kept: one for each picture and sampling drawn.
func (textures *Textures[Handle]) Len() int { return len(textures.bySampling) }
