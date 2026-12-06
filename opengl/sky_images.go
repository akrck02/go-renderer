package opengl

// The sky's pictures (scene.SkyImage): uploaded once in each context that shows them, bound to the
// sky's program with placeholders where a scene has none, and forgotten when no scene shows them.

import (
	"image"
	"image/draw"
	"slices"
	"weak"

	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// placeholderTextures fill the image units of the sky when there is no image: some drivers check
// every sampler on every draw, even the ones the shader does not read.
type placeholderTextures struct {
	panorama, cube uint32
}

// bindSkyImage uploads the image once and binds it to its texture unit; kind tells the shader
// whether it is absent (0), a panorama (1) or a cube (2).
func (renderer *skyRenderer) bindSkyImage(program *shaderProgram, skyImage *scene.SkyImage, kindName, panoramaName, cubeName string, panoramaUnit, cubeUnit int32) {
	program.setInteger(panoramaName, panoramaUnit)
	program.setInteger(cubeName, cubeUnit)
	if skyImage == nil {
		program.setInteger(kindName, 0)
		return
	}
	texture := uploadSkyImage(renderer.owner, skyImage)
	if skyImage.IsCube() {
		gl.ActiveTexture(gl.TEXTURE0 + uint32(cubeUnit))
		gl.BindTexture(gl.TEXTURE_CUBE_MAP, texture)
		program.setInteger(kindName, 2)
	} else {
		gl.ActiveTexture(gl.TEXTURE0 + uint32(panoramaUnit))
		gl.BindTexture(gl.TEXTURE_2D, texture)
		program.setInteger(kindName, 1)
	}
	gl.ActiveTexture(gl.TEXTURE0)
}

func newPlaceholderTextures() placeholderTextures {
	black := image.NewRGBA(image.Rect(0, 0, 1, 1))
	faces := [6]image.Image{black, black, black, black, black, black}
	return placeholderTextures{panorama: uploadPanoramaTexture(black), cube: uploadCubeTexture(faces)}
}

// bind puts the placeholders on the panorama and cube units; real images replace them afterwards.
func (placeholders placeholderTextures) bind(dayPanorama, nightPanorama, dayCube, nightCube int32) {
	for _, unit := range []int32{dayPanorama, nightPanorama} {
		gl.ActiveTexture(gl.TEXTURE0 + uint32(unit))
		gl.BindTexture(gl.TEXTURE_2D, placeholders.panorama)
	}
	for _, unit := range []int32{dayCube, nightCube} {
		gl.ActiveTexture(gl.TEXTURE0 + uint32(unit))
		gl.BindTexture(gl.TEXTURE_CUBE_MAP, placeholders.cube)
	}
	gl.ActiveTexture(gl.TEXTURE0)
}

// uploadSkyImage gives the image's texture in the owner's context, uploading it the first time.
func uploadSkyImage(owner contextOwner, skyImage *scene.SkyImage) uint32 {
	contexts := handles.In[SceneRenderer, uint32](&skyImage.GPU)
	if texture, _, uploaded := contexts.Of(owner); uploaded {
		return texture
	}
	var texture uint32
	if skyImage.IsCube() {
		texture = uploadCubeTexture(skyImage.Faces)
	} else {
		texture = uploadPanoramaTexture(skyImage.Equirectangular)
	}
	contexts.Set(owner, texture, 0) // a sky image never changes
	return texture
}

// keepImagesShownBy records the sky and its images the scene was just drawn with, and deletes, in
// this renderer's context, the constellations of skies no scene shows any more
// (deleteUnshownConstellations) and the textures of the images no scene shows any more: those its last draw
// showed and this one does not, and those of scenes the program let go of. A sky image is kept
// by the scene, not by the renderer, so a texture left with a replaced image would stay on the GPU
// for as long as the renderer lives. Counting per scene keeps the images of several scenes drawn
// into one frame (DrawIn), each with its own sky, where keeping only the last draw's deleted
// and uploaded them all again in every frame. The image forgets its texture too, so drawn again
// it is uploaded again.
func (renderer *skyRenderer) keepImagesShownBy(world *scene.Scene) {
	sky := world.Environment.EffectiveSky()
	shown := [2]*scene.SkyImage{sky.DayImage, sky.NightImage}
	renderer.forgetCollectedScenes()
	key := weak.Make(world)
	index := slices.IndexFunc(renderer.uses, func(use skyUse) bool { return use.world == key })
	if index < 0 {
		renderer.uses = append(renderer.uses, skyUse{world: key, sky: sky, images: shown})
	} else {
		renderer.unused = append(renderer.unused, renderer.uses[index].images[:]...)
		renderer.uses[index].sky, renderer.uses[index].images = sky, shown
	}
	renderer.deleteUnshownConstellations()
	for _, image := range renderer.unused {
		if image != nil && !renderer.shown(image) {
			forgetSkyImage(renderer.owner, image)
		}
	}
	clear(renderer.unused) // the list is reused: its images must not stay reachable from it
	renderer.unused = renderer.unused[:0]
}

// forgetCollectedScenes drops the uses of scenes the program let go of, adding their images to
// the unused ones.
func (renderer *skyRenderer) forgetCollectedScenes() {
	kept := renderer.uses[:0]
	for _, use := range renderer.uses {
		if use.world.Value() == nil {
			renderer.unused = append(renderer.unused, use.images[:]...)
			continue
		}
		kept = append(kept, use)
	}
	clear(renderer.uses[len(kept):]) // the dropped uses' images may be collected
	renderer.uses = kept
}

// shown tells whether a scene's last draw showed the image.
func (renderer *skyRenderer) shown(image *scene.SkyImage) bool {
	for _, use := range renderer.uses {
		if use.images[0] == image || use.images[1] == image {
			return true
		}
	}
	return false
}

// forgetSkyImage deletes the image's texture in the owner's context and drops it from the image.
func forgetSkyImage(owner contextOwner, skyImage *scene.SkyImage) {
	contexts := handles.Kept[SceneRenderer, uint32](&skyImage.GPU)
	if contexts == nil {
		return // never uploaded anywhere: forgetting it makes no list to forget
	}
	texture, _, uploaded := contexts.Of(owner)
	if !uploaded {
		return
	}
	gl.DeleteTextures(1, &texture)
	*contexts = slices.DeleteFunc(*contexts, func(entry handles.Entry[SceneRenderer, uint32]) bool { return entry.Owner == owner })
}

func uploadPanoramaTexture(panorama image.Image) uint32 {
	var texture uint32
	gl.GenTextures(1, &texture)
	gl.BindTexture(gl.TEXTURE_2D, texture)
	uploadImage(gl.TEXTURE_2D, panorama)
	gl.GenerateMipmap(gl.TEXTURE_2D)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.REPEAT)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)
	gl.BindTexture(gl.TEXTURE_2D, 0)
	return texture
}

func uploadCubeTexture(faces [6]image.Image) uint32 {
	var texture uint32
	gl.GenTextures(1, &texture)
	gl.BindTexture(gl.TEXTURE_CUBE_MAP, texture)
	for faceNumber, face := range faces {
		uploadImage(gl.TEXTURE_CUBE_MAP_POSITIVE_X+uint32(faceNumber), face)
	}
	gl.TexParameteri(gl.TEXTURE_CUBE_MAP, gl.TEXTURE_MIN_FILTER, gl.LINEAR)
	gl.TexParameteri(gl.TEXTURE_CUBE_MAP, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
	for _, wrap := range []uint32{gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T, gl.TEXTURE_WRAP_R} {
		gl.TexParameteri(gl.TEXTURE_CUBE_MAP, wrap, gl.CLAMP_TO_EDGE)
	}
	gl.BindTexture(gl.TEXTURE_CUBE_MAP, 0)
	return texture
}

// uploadImage sends an image as its colours are; the sky's shader turns them into linear light by
// the power 2.2, as for every picture (pictureColor in the scene's shader).
func uploadImage(target uint32, source image.Image) {
	pixels := toRGBA(source)
	size := pixels.Bounds().Size()
	gl.PixelStorei(gl.UNPACK_ALIGNMENT, 1)
	gl.TexImage2D(target, 0, gl.RGBA8, int32(size.X), int32(size.Y), 0, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(pixels.Pix))
}

func toRGBA(source image.Image) *image.RGBA {
	if pixels, isRGBA := source.(*image.RGBA); isRGBA && pixels.Stride == pixels.Rect.Dx()*4 {
		return pixels
	}
	bounds := source.Bounds()
	pixels := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(pixels, pixels.Bounds(), source, bounds.Min, draw.Src)
	return pixels
}
