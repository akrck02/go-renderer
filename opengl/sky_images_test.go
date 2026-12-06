package opengl

import (
	"image"
	"runtime"
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/scene"
)

// skyPanorama is a small sky image, a new one each call.
func skyPanorama() *scene.SkyImage {
	return &scene.SkyImage{Equirectangular: image.NewRGBA(image.Rect(0, 0, 8, 4))}
}

// skyTexture is the texture a renderer uploaded for a sky image, and whether it has one.
func skyTexture(renderer *SceneRenderer, skyImage *scene.SkyImage) (uint32, bool) {
	texture, _, found := handles.In[SceneRenderer, uint32](&skyImage.GPU).Of(renderer.self)
	return texture, found
}

// A sky whose image is replaced again and again (a day that changes its panorama, a program
// trying skies) keeps on the GPU only the textures of the images it draws: each replaced image's
// texture is deleted, and the image forgets it, so drawn again it is uploaded again.
func TestASkyImageReplacedIsDeletedFromTheGPU(test *testing.T) {
	const replacements = 20
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	sky := scene.DefaultSky()
	world.Environment.Sky = sky
	night := skyPanorama()
	sky.NightImage = night
	var textures []uint32
	var replaced []*scene.SkyImage
	for range replacements {
		sky.DayImage = skyPanorama()
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
		texture, found := skyTexture(renderer, sky.DayImage)
		if !found {
			test.Fatal("the day image was not uploaded")
		}
		textures = append(textures, texture)
		replaced = append(replaced, sky.DayImage)
	}
	dayTexture, _ := skyTexture(renderer, sky.DayImage)
	nightTexture, _ := skyTexture(renderer, night)
	for index, texture := range textures[:replacements-1] {
		// a deleted name may be given again to a later image, so a name still alive must be
		// one of the images drawn now
		if gl.IsTexture(texture) && texture != dayTexture && texture != nightTexture {
			test.Errorf("the texture of replaced day image %d is still on the GPU", index)
		}
		if _, found := skyTexture(renderer, replaced[index]); found {
			test.Errorf("replaced day image %d still names its deleted texture", index)
		}
	}
	if !gl.IsTexture(dayTexture) || !gl.IsTexture(nightTexture) {
		test.Error("the textures of the images still drawn were deleted")
	}
}

// A scene the program let go of stops keeping its sky image: once it is collected, the next draw
// of another scene deletes the image's texture, so a program that opens and closes views, each
// under its own sky, does not fill the GPU with skies nobody shows.
func TestTheSkyImageOfASceneLetGoOfIsDeletedFromTheGPU(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	_, lens := twoTintedQuads()
	kept, _ := skyWorld()
	closed, closedImage := skyWorld()
	renderer.DrawIn(closed, lens, Area{Width: texturedWidth, Height: texturedHeight}, 0)
	texture, found := skyTexture(renderer, closedImage)
	if !found {
		test.Fatal("the closed view's sky image was not uploaded")
	}
	closed = nil
	runtime.GC()
	renderer.DrawIn(kept, lens, Area{Width: texturedWidth, Height: texturedHeight}, 0)
	if _, found := skyTexture(renderer, closedImage); found {
		test.Error("the sky image of a scene let go of still names its texture")
	}
	if keptTexture, _ := skyTexture(renderer, kept.Environment.EffectiveSky().DayImage); gl.IsTexture(texture) && texture != keptTexture {
		test.Error("the texture of a scene let go of is still on the GPU")
	}
}
