package opengl

import (
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 98: sky images drawn by more than one scene or renderer on one context, since
// b5120cb deletes the texture of an image a frame no longer draws.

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
	test.Skip("hunter: one renderer drawing two scenes with different sky images (DrawIn) deletes and uploads both images again in every frame, each scene's draw taking the other's sky for a replaced one (severity 2, regression b5120cb)")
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
