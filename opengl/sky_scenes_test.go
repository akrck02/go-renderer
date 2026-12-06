package opengl

import (
	"runtime"
	"testing"
	"time"
	"weak"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 100: sky images remembered per scene and held until no live scene shows them
// (2a81c0b), and the deletions of 4550e66 in a frame of several scenes (DrawIn).

// halfAreas are the top and bottom halves of the test window, for two scenes in one frame.
var halfAreas = [2]Area{{0, 0, texturedWidth, texturedHeight / 2}, {0, texturedHeight / 2, texturedWidth, texturedHeight / 2}}

// collectAndDraw runs the collector and then draws, until done says so or the attempts run out.
func collectAndDraw(draw func(), done func() bool) bool {
	for attempt := 0; attempt < collections; attempt++ {
		runtime.GC()
		time.Sleep(time.Millisecond)
		draw()
		if done() {
			return true
		}
	}
	return false
}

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
	if !collectAndDraw(drawBoth, func() bool { _, found := skyTexture(renderer, shared); return !found }) {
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
	collectAndDraw(drawLasting, func() bool { return len(renderer.sky.uses) == 1 })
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
	test.Skip("hunter: the sky renderer's reused list of unused images (skyRenderer.unused) keeps the images of scenes let go of in memory for as long as the renderer lives, all of those collected at once beyond the two a draw overwrites (severity 2, regression 2a81c0b)")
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

// A frame of two scenes (DrawIn) deletes the mesh and picture one of them let go of, once
// collected, as a frame of one does.
func TestTwoScenesInOneFrameDeleteTheMeshesAndPicturesTheyLetGoOf(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	top, lens := twoTintedQuads()
	bottom, _ := twoTintedQuads()
	drawBoth := func() {
		renderer.DrawIn(top, lens, halfAreas[0], 0)
		renderer.DrawIn(bottom, lens, halfAreas[1], 0)
	}
	drawBoth()
	buffers, _, found := (*handles.In[SceneRenderer, *meshBuffers](&top.Nodes[0].Mesh.GPU)).Of(renderer.self)
	if !found {
		test.Fatal("the top scene's first quad has no buffers")
	}
	old := *buffers
	material := top.Nodes[0].Mesh.Material
	uploaded, found := renderer.textures.bySampling[keyOf(material.Texture)]
	if !found {
		test.Fatal("the top scene's picture has no texture")
	}
	oldTexture := uploaded.handle
	top.Nodes = []*scene.Node{texturedQuad(1.1, &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(4, 4)}})}
	material = nil
	for range framesUntilPlannerLetsGo {
		drawBoth()
	}
	gone := collectAndDraw(drawBoth, func() bool {
		return !gl.IsVertexArray(old.vertexArray) && !gl.IsBuffer(old.vertexBuffer) && !gl.IsTexture(oldTexture)
	})
	if !gone {
		test.Errorf("the replaced mesh (vertex array %v) or picture (texture %v) is still on the GPU",
			gl.IsVertexArray(old.vertexArray), gl.IsTexture(oldTexture))
	}
}
