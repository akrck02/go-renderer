package opengl

import (
	"image"
	"image/color"
	"runtime"
	"testing"
	"weak"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/opengl/overlay"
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

// skyWorld is the textured test scene under a sky with a day image of its own.
func skyWorld() (*scene.Scene, *scene.SkyImage) {
	world, _ := twoTintedQuads()
	sky := scene.DefaultSky()
	sky.DayImage = skyPanorama()
	world.Environment.Sky = sky
	return world, sky.DayImage
}

// One renderer drawing two scenes into one frame (DrawIn, a preview of a console's two screens),
// each under its own sky image, keeps both images' textures from frame to frame: drawing one scene
// does not delete the other's sky, to upload it again in the next frame.
func TestTwoScenesInOneFrameKeepTheirSkyImagesUploaded(test *testing.T) {
	const frames = 5
	renderer := newTextureTestRenderer(test)
	_, lens := twoTintedQuads()
	top, topImage := skyWorld()
	bottom, bottomImage := skyWorld()
	halves := [2]Area{{0, 0, texturedWidth, texturedHeight / 2}, {0, texturedHeight / 2, texturedWidth, texturedHeight / 2}}
	drawFrame := func() {
		renderer.DrawIn(top, lens, halves[0], 0)
		renderer.DrawIn(bottom, lens, halves[1], 0)
	}
	drawFrame()
	topTexture, _ := skyTexture(renderer, topImage)
	uploadsAgain := 0
	for range frames {
		drawFrame()
		if _, found := skyTexture(renderer, topImage); !found {
			uploadsAgain++
		}
	}
	if uploadsAgain > 0 {
		test.Errorf("in %d frames the top scene's sky image lost its texture after the bottom scene was drawn %d times", frames, uploadsAgain)
	}
	if texture, found := skyTexture(renderer, topImage); !found || texture != topTexture || !gl.IsTexture(texture) {
		test.Errorf("the top sky's texture is %d (found %v), %d at first", texture, found, topTexture)
	}
	if _, found := skyTexture(renderer, bottomImage); !found {
		test.Error("the bottom sky image has no texture after its scene was drawn")
	}
}

// Two renderers on one context drawing one sky image in turn (a main view and an editor's
// preview) each keep their own texture of it: when the first moves on to another image it deletes
// only its own, and the second goes on drawing with the texture it has.
func TestTwoRenderersDrawingOneSkyImageKeepTheirOwnTextures(test *testing.T) {
	first := newTextureTestRenderer(test)
	second := newTestSceneRendererOnCurrentContext(test)
	world, image := skyWorld()
	_, lens := twoTintedQuads()
	for range 2 {
		first.Draw(world, lens, texturedWidth, texturedHeight, 0)
		second.Draw(world, lens, texturedWidth, texturedHeight, 0)
	}
	secondTexture, found := skyTexture(second, image)
	if !found {
		test.Fatal("the second renderer did not upload the sky image")
	}
	firstTexture, _ := skyTexture(first, image)
	if firstTexture == secondTexture {
		test.Fatalf("both renderers name texture %d for one image", firstTexture)
	}
	world.Environment.Sky.DayImage = skyPanorama()
	first.Draw(world, lens, texturedWidth, texturedHeight, 0)
	world.Environment.Sky.DayImage = image
	if gl.IsTexture(firstTexture) {
		test.Error("the first renderer's texture of the image it replaced is still on the GPU")
	}
	if texture, found := skyTexture(second, image); !found || texture != secondTexture || !gl.IsTexture(texture) {
		test.Errorf("the second renderer's texture is %d (found %v, alive %v), %d before", texture, found, gl.IsTexture(texture), secondTexture)
	}
	second.Draw(world, lens, texturedWidth, texturedHeight, 0)
	if texture, _ := skyTexture(second, image); texture != secondTexture {
		test.Errorf("the second renderer uploaded the image again, as texture %d", texture)
	}
}

// newTestSceneRendererOnCurrentContext makes another scene renderer on the context already
// current, without shadows, as newTextureTestRenderer does.
func newTestSceneRendererOnCurrentContext(test *testing.T) *SceneRenderer {
	test.Helper()
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = false
	return renderer
}

// halfAreas are the top and bottom halves of the test window, for two scenes in one frame.
var halfAreas = [2]Area{{0, 0, texturedWidth, texturedHeight / 2}, {0, texturedHeight / 2, texturedWidth, texturedHeight / 2}}

// An image two scenes show (one panorama for a game's view and its preview) keeps its texture
// while either still shows it: when one scene moves to another image, and until the other is let
// go of too.
func TestASkyImageSharedByTwoScenesStaysWhileEitherShowsIt(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	_, lens := twoTintedQuads()
	first, shared := skyWorld()
	second, _ := skyWorld()
	second.Environment.Sky.DayImage = shared
	drawBoth := func() {
		renderer.DrawIn(first, lens, halfAreas[0], 0)
		if second != nil {
			renderer.DrawIn(second, lens, halfAreas[1], 0)
		}
	}
	drawBoth()
	texture, found := skyTexture(renderer, shared)
	if !found {
		test.Fatal("the shared image was not uploaded")
	}
	first.Environment.Sky.DayImage = skyPanorama()
	drawBoth()
	if now, found := skyTexture(renderer, shared); !found || now != texture || !gl.IsTexture(texture) {
		test.Fatalf("the shared image lost its texture when one scene moved on, while the other still shows it")
	}
	second = nil // the preview is closed
	if !collectortest.WaitFor(func() bool { _, found := skyTexture(renderer, shared); return !found }, drawBoth) {
		test.Error("the shared image keeps its texture after the last scene showing it was let go of")
	}
}

// dropShortLivedScenes draws a number of scenes, each under its own sky, into a renderer that
// goes on drawing one lasting scene, and lets them go. It returns their images, held weakly, and
// their textures.
func dropShortLivedScenes(renderer *SceneRenderer, scenes int) ([]weak.Pointer[scene.SkyImage], []uint32, func()) {
	_, lens := twoTintedQuads()
	lasting, _ := skyWorld()
	var images []weak.Pointer[scene.SkyImage]
	var textures []uint32
	for range scenes {
		passing, image := skyWorld()
		renderer.DrawIn(passing, lens, halfAreas[0], 0)
		texture, _ := skyTexture(renderer, image)
		textures = append(textures, texture)
		images = append(images, weak.Make(image))
	}
	drawLasting := func() { renderer.DrawIn(lasting, lens, halfAreas[1], 0) }
	collectortest.WaitFor(func() bool { return len(renderer.sky.uses) == 1 }, drawLasting)
	return images, textures, drawLasting
}

// shortLivedScenes is how many scenes a level-after-level program has made and let go of.
const shortLivedScenes = 30

// A program that makes many short-lived scenes, each under its own sky (a level after another, a
// preview opened and closed), leaves none of their textures: the renderer's list of scenes does
// not grow, and the images' textures are deleted once the scenes are collected.
func TestShortLivedScenesLeaveNoSkyTexturesBehind(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	_, textures, _ := dropShortLivedScenes(renderer, shortLivedScenes)
	if uses := len(renderer.sky.uses); uses != 1 {
		test.Errorf("the renderer remembers %d scenes, one of them alive", uses)
	}
	lastingTexture := uint32(0)
	for _, use := range renderer.sky.uses {
		lastingTexture, _ = skyTexture(renderer, use.images[0])
	}
	for index, texture := range textures {
		if gl.IsTexture(texture) && texture != lastingTexture {
			test.Errorf("the texture of short-lived scene %d's image is still on the GPU", index)
		}
	}
}

// The images of scenes let go of can be collected too: a panorama 4096 texels wide weighs 32 MiB
// in memory, and a renderer that lives on keeps nothing of a scene it no longer draws.
func TestShortLivedScenesLeaveNoSkyImagesInMemory(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	images, _, drawLasting := dropShortLivedScenes(renderer, shortLivedScenes)
	for range 5 {
		drawLasting()
		runtime.GC()
	}
	kept := 0
	for _, image := range images {
		if image.Value() != nil {
			kept++
		}
	}
	if kept > 0 {
		test.Errorf("%d of %d images of scenes let go of are still held in memory", kept, shortLivedScenes)
	}
	runtime.KeepAlive(renderer) // a program's renderer lives on, and so does what it holds
}

// A sky image a scene named but no renderer ever drew is forgotten when the scene stops showing
// it: forgetting must leave it as it was, not make it a list of uploads to hold nothing.
func TestForgettingASkyImageNeverUploadedLeavesItUntouched(test *testing.T) {
	var image scene.SkyImage
	var noRenderer contextOwner // no context is needed: nothing was uploaded to delete
	forgetSkyImage(noRenderer, &image)
	if image.GPU != nil {
		test.Errorf("forgetting an image never uploaded left %T in it", image.GPU)
	}
}

// A sky image is uploaded once and kept in SkyImage.GPU. A program that makes a night sky by copying
// a day sky already drawn (night := *day, with a picture of its own) carries the day's handles, so
// the night is drawn with the day's picture: nothing tells a copy from the image it came from.
func TestASkyImageCopiedFromADrawnOneGetsATextureOfItsOwn(test *testing.T) {
	owner := handlesTestOwner(test)
	day := &scene.SkyImage{Equirectangular: filled(color.RGBA{R: 200, G: 220, B: 255, A: 255})}
	drawn := uploadSkyImage(owner, day)
	night := *day
	night.Equirectangular = filled(color.RGBA{B: 20, A: 255})
	if texture := uploadSkyImage(owner, &night); texture == drawn {
		test.Errorf("the night was given the day's texture %d, which holds the day's picture", texture)
	}
}

// filled is a small panorama of one colour.
func filled(colour color.RGBA) image.Image {
	const width, height = 8, 4
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for index := 0; index < len(picture.Pix); index += 4 {
		picture.Pix[index], picture.Pix[index+1], picture.Pix[index+2], picture.Pix[index+3] = colour.R, colour.G, colour.B, colour.A
	}
	return picture
}
