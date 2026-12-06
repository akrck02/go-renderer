package opengl

import (
	"runtime"
	"testing"
	"time"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 95: textures, framebuffers and programs the desktop scene renderer makes, and
// whether it deletes them once nothing uses them, asked of the driver itself.

// A program that gives a material a new picture again and again keeps one texture on the GPU:
// the texture of each picture it let go of is deleted once the picture is collected. Before, each
// stayed, by its picture's ID, for as long as the renderer lived.
func TestAMaterialGivenNewPicturesDeletesTheTexturesItLetGoOf(test *testing.T) {
	const pictures, spare = 50, 2
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	material := world.Nodes[0].Mesh.Material
	var handles []uint32
	for range pictures {
		material.Texture = &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
		handles = append(handles, renderer.textures.bySampling[keyOf(material.Texture)].handle)
	}
	live := liveTextures(handles)
	for attempt := 0; attempt < collections && live > spare; attempt++ {
		runtime.GC() // a picture's texture goes once the collector frees the picture
		time.Sleep(time.Millisecond)
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
		live = liveTextures(handles)
	}
	if live > spare {
		test.Errorf("%d of the %d pictures' textures are still on the GPU", live, pictures)
	}
}

// liveTextures counts the textures among handles the driver still holds.
func liveTextures(handles []uint32) int {
	live := 0
	for _, handle := range handles {
		if gl.IsTexture(handle) {
			live++
		}
	}
	return live
}

// A shadow map made again at another resolution (a quality setting changed) deletes the one it
// replaces: its depth texture, its framebuffer and its two programs. At the default 4096 texels
// a side, each depth texture left behind holds 64 MiB of video memory.
func TestAShadowMapMadeAgainDeletesTheOneItReplaces(test *testing.T) {
	test.Skip("hunter: matchShadowResolution drops the old shadow map without deleting its depth texture, framebuffer or programs: every resolution change leaves them on the GPU (severity 2, pre-existing)")
	renderer := newTextureTestRenderer(test)
	renderer.Shadows.Enabled = true
	world, lens := twoTintedQuads()
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	old := renderer.shadow
	for _, resolution := range []int32{1024, 2048, 512} {
		renderer.Shadows.Resolution = resolution
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	}
	if renderer.shadow == old {
		test.Fatal("the shadow map was not made again")
	}
	if gl.IsTexture(old.depthTexture) || gl.IsFramebuffer(old.framebuffer) || gl.IsProgram(old.programs.plain.handle) || gl.IsProgram(old.programs.masked.handle) {
		test.Errorf("the replaced shadow map is still on the GPU: texture %v, framebuffer %v, programs %v and %v",
			gl.IsTexture(old.depthTexture), gl.IsFramebuffer(old.framebuffer), gl.IsProgram(old.programs.plain.handle), gl.IsProgram(old.programs.masked.handle))
	}
}
