package opengl

import (
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/draw2d"
)

// offscreenTarget makes a framebuffer of the test's size, with a colour texture and a depth
// buffer, as a program drawing a frame for later (a mirror, a capture) would, and binds it.
func offscreenTarget(test *testing.T, width, height int) uint32 {
	test.Helper()
	var framebuffer, color, depth uint32
	gl.GenFramebuffers(1, &framebuffer)
	gl.BindFramebuffer(gl.FRAMEBUFFER, framebuffer)
	gl.GenTextures(1, &color)
	gl.BindTexture(gl.TEXTURE_2D, color)
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, int32(width), int32(height), 0, gl.RGBA, gl.UNSIGNED_BYTE, nil)
	gl.FramebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, color, 0)
	gl.GenRenderbuffers(1, &depth)
	gl.BindRenderbuffer(gl.RENDERBUFFER, depth)
	gl.RenderbufferStorage(gl.RENDERBUFFER, gl.DEPTH_COMPONENT24, int32(width), int32(height))
	gl.FramebufferRenderbuffer(gl.FRAMEBUFFER, gl.DEPTH_ATTACHMENT, gl.RENDERBUFFER, depth)
	if status := gl.CheckFramebufferStatus(gl.FRAMEBUFFER); status != gl.FRAMEBUFFER_COMPLETE {
		test.Fatalf("the test's framebuffer is incomplete: %#x", status)
	}
	test.Cleanup(func() {
		gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
		gl.DeleteFramebuffers(1, &framebuffer)
		gl.DeleteTextures(1, &color)
		gl.DeleteRenderbuffers(1, &depth)
	})
	return framebuffer
}

// Draw promises the current framebuffer. The shadow pass binds its own and then framebuffer 0,
// not the one it found, so the scene after it, and the overlay that now follows the binding
// (DrawOverlay reads DRAW_FRAMEBUFFER_BINDING), land in the window instead.
func TestASceneWithShadowsIsDrawnIntoTheFramebufferItWasGiven(test *testing.T) {
	test.Skip("hunter: with shadows on, the scene and its overlay leave the caller's framebuffer for the window (severity 2)")
	renderer := newTextureTestRenderer(test)
	renderer.Shadows.Enabled = true
	world, lens := twoTintedQuads()
	world.Overlay.Drawing = &draw2d.List{}
	world.Overlay.Drawing.Rectangle(draw2d.Rectangle{Width: 16, Height: 16}, 0, green, draw2d.Color{}, 0)
	gl.Viewport(0, 0, texturedWidth, texturedHeight)
	gl.ClearColor(1, 0, 1, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT)
	framebuffer := offscreenTarget(test, texturedWidth, texturedHeight)
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	var bound int32
	gl.GetIntegerv(gl.DRAW_FRAMEBUFFER_BINDING, &bound)
	if uint32(bound) != framebuffer {
		test.Errorf("framebuffer %d is bound after the frame, wanted the caller's %d", bound, framebuffer)
	}
	gl.BindFramebuffer(gl.FRAMEBUFFER, framebuffer)
	checkPixel(test, "the overlay in the caller's framebuffer", 4, 4, texturedHeight, [3]uint8{0, 255, 0}, blendingTolerance)
	gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
	checkPixel(test, "the window, which no one drew into", texturedWidth/2, 64, texturedHeight, [3]uint8{255, 0, 255}, 0)
	checkPixel(test, "the window's corner", 4, 4, texturedHeight, [3]uint8{255, 0, 255}, 0)
}

// The same frame without shadows stays in the caller's framebuffer: what the finding above
// breaks is only the shadow pass's.
func TestASceneWithoutShadowsIsDrawnIntoTheFramebufferItWasGiven(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	world.Overlay.Drawing = &draw2d.List{}
	world.Overlay.Drawing.Rectangle(draw2d.Rectangle{Width: 16, Height: 16}, 0, green, draw2d.Color{}, 0)
	gl.Viewport(0, 0, texturedWidth, texturedHeight)
	gl.ClearColor(1, 0, 1, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT)
	framebuffer := offscreenTarget(test, texturedWidth, texturedHeight)
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	var bound int32
	gl.GetIntegerv(gl.DRAW_FRAMEBUFFER_BINDING, &bound)
	if uint32(bound) != framebuffer {
		test.Errorf("framebuffer %d is bound after the frame, wanted the caller's %d", bound, framebuffer)
	}
	gl.BindFramebuffer(gl.FRAMEBUFFER, framebuffer)
	checkPixel(test, "the overlay in the caller's framebuffer", 4, 4, texturedHeight, [3]uint8{0, 255, 0}, blendingTolerance)
	gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
	checkPixel(test, "the window, which no one drew into", texturedWidth/2, 64, texturedHeight, [3]uint8{255, 0, 255}, 0)
	if code := gl.GetError(); code != gl.NO_ERROR {
		test.Errorf("OpenGL error %#x after the frame", code)
	}
}
