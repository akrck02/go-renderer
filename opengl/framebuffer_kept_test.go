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

// A caller may draw into one framebuffer while another is bound for reading (the window, to read
// back from later). The scene remembers and restores both, but the overlay's frosted glass binds
// its framebuffers for drawing and reading at once and ends on the draw one: after the frame the
// caller reads from the framebuffer it drew into, not the one it bound for reading.
func TestAFrostedPanelBlursTheFramebufferDrawnIntoWhenAnotherIsRead(test *testing.T) {
	test.Skip("hunter: a frame with glass leaves the draw framebuffer bound for reading, not the caller's read one (severity 2)")
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	world.Overlay.Drawing = &draw2d.List{}
	world.Overlay.Drawing.Backdrop(draw2d.Rectangle{X: 32, Y: 32, Width: 192, Height: 64}, 0, 6)
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0) // on the window: makes the glass's targets
	gl.Viewport(0, 0, texturedWidth, texturedHeight)
	gl.ClearColor(1, 0, 1, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT) // the window, magenta: what the glass must not show
	framebuffer := offscreenTarget(test, texturedWidth, texturedHeight)
	gl.BindFramebuffer(gl.READ_FRAMEBUFFER, 0)
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	var read int32
	gl.GetIntegerv(gl.READ_FRAMEBUFFER_BINDING, &read)
	if read != 0 {
		test.Errorf("framebuffer %d is bound for reading after the frame, wanted the caller's 0", read)
	}
	checkNoMagentaUnderTheGlass(test, framebuffer, "with the window read")
}

// The glass's targets are made on the first frame that has glass (and again when the size
// changes). Making them binds framebuffer 0 (gles newTarget), and the frame is copied for the blur
// after that: so that frame blurs the window, not the caller's framebuffer. Shadows or not, the
// first frost of a frame drawn offscreen shows what is on the window.
func TestTheFirstFrostedFrameBlursTheFramebufferItIsDrawnInto(test *testing.T) {
	test.Skip("hunter: the first frame with glass, or after a resize, blurs framebuffer 0 instead of the caller's (severity 2)")
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	world.Overlay.Drawing = &draw2d.List{}
	world.Overlay.Drawing.Backdrop(draw2d.Rectangle{X: 32, Y: 32, Width: 192, Height: 64}, 0, 6)
	gl.Viewport(0, 0, texturedWidth, texturedHeight)
	gl.ClearColor(1, 0, 1, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT) // the window, magenta: what the glass must not show
	framebuffer := offscreenTarget(test, texturedWidth, texturedHeight)
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	checkNoMagentaUnderTheGlass(test, framebuffer, "the first frame")
}

// Once the glass's targets exist, a frame drawn offscreen blurs its own framebuffer, and leaves
// it bound for drawing and reading.
func TestALaterFrostedFrameBlursTheFramebufferItIsDrawnInto(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	renderer.Shadows.Enabled = true
	world, lens := twoTintedQuads()
	world.Overlay.Drawing = &draw2d.List{}
	world.Overlay.Drawing.Backdrop(draw2d.Rectangle{X: 32, Y: 32, Width: 192, Height: 64}, 0, 6)
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0) // on the window: makes the targets
	gl.ClearColor(1, 0, 1, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT)
	framebuffer := offscreenTarget(test, texturedWidth, texturedHeight)
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	var drawn, read int32
	gl.GetIntegerv(gl.DRAW_FRAMEBUFFER_BINDING, &drawn)
	gl.GetIntegerv(gl.READ_FRAMEBUFFER_BINDING, &read)
	if uint32(drawn) != framebuffer || uint32(read) != framebuffer {
		test.Errorf("after the frame %d is drawn into and %d read; want the caller's %d for both", drawn, read, framebuffer)
	}
	checkNoMagentaUnderTheGlass(test, framebuffer, "a later frame")
	if code := gl.GetError(); code != gl.NO_ERROR {
		test.Errorf("OpenGL error %#x after the frame", code)
	}
}

// checkNoMagentaUnderTheGlass reads the middle of the glass in a framebuffer: the window's
// magenta there means the blur copied the window.
func checkNoMagentaUnderTheGlass(test *testing.T, framebuffer uint32, frame string) {
	test.Helper()
	gl.BindFramebuffer(gl.READ_FRAMEBUFFER, framebuffer)
	if under := pixelFromTop(texturedWidth/2, 64, texturedHeight); under[0] > 200 && under[2] > 200 && under[1] < 100 {
		test.Errorf("%s: the glass shows %v, the window's magenta", frame, under)
	}
}
