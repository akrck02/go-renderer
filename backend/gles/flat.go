package gles

import (
	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// FlatRenderer draws a 2D draw list on a plain background, with no scene, sky or camera. It is the
// window of an application that is only an interface, with one draw call per frame. It also
// paints a scene's overlay over a frame another renderer drew (DrawOverlay): opengl.SceneRenderer's.
// Create and use it where the graphics context lives.
type FlatRenderer struct {
	// Target is the framebuffer Draw draws into: 0, the screen, unless the caller made one to
	// draw a picture offscreen.
	Target Framebuffer
	// LinearOutput makes the colours, which are the screen's (sRGB), be written linear: for a
	// target that encodes sRGB itself, as a headset's panel does, where they would otherwise come
	// out twice as light.
	LinearOutput bool

	functions Functions
	quads     *quadPass
}

// NewFlatRenderer compiles the shaders and prepares the atlas; text is drawn in fonts
// (overlay.Fonts{} for the default ones). It asks the device for its Limits once, here.
func NewFlatRenderer(functions Functions, fonts overlay.Fonts) (*FlatRenderer, error) {
	quads, err := newQuadPass(functions, fonts)
	if err != nil {
		return nil, err
	}
	return &FlatRenderer{functions: functions, quads: quads}, nil
}

// Draw clears the target framebuffer (width × height pixels) to the background colour, its alpha
// premultiplied (0 leaves it see-through where nothing is painted), and paints the list. scale is
// framebuffer pixels per layout pixel: 2 on a high-density screen. A size of zero or less (a
// minimised window) draws nothing.
func (renderer *FlatRenderer) Draw(list *draw2d.List, background draw2d.Color, width, height int, scale float32) {
	if width <= 0 || height <= 0 {
		return
	}
	renderer.functions.BindFramebuffer(FramebufferTarget, renderer.Target)
	renderer.quads.target = renderer.Target
	renderer.quads.linearOutput = renderer.LinearOutput
	renderer.functions.SetViewport(0, 0, width, height)
	if renderer.LinearOutput {
		background = screenToLinear(background)
	}
	// premultiplied by its alpha, as a compositor blends a picture: a see-through background lets
	// what is behind the picture show where nothing is painted (a pill-shaped label on a panel)
	alpha := background[3]
	renderer.functions.SetClearColor(background[0]*alpha, background[1]*alpha, background[2]*alpha, alpha)
	renderer.functions.Clear(ColorBufferBit)
	renderer.quads.paintFlat(list, width, height, scale)
}

// DrawOverlay paints a scene's overlay (its labels, which follow their nodes through
// viewProjection, its header, notices and drawing) over what the target framebuffer (width ×
// height pixels) holds, without clearing it. scale is framebuffer pixels per layout pixel. A size
// of zero or less draws nothing.
func (renderer *FlatRenderer) DrawOverlay(world *scene.Scene, viewProjection graphics.Matrix, width, height int, scale float32) {
	if width <= 0 || height <= 0 {
		return
	}
	renderer.functions.BindFramebuffer(FramebufferTarget, renderer.Target)
	renderer.quads.target = renderer.Target
	renderer.quads.linearOutput = renderer.LinearOutput
	renderer.functions.SetViewport(0, 0, width, height)
	renderer.quads.paintScene(world, viewProjection, width, height, scale)
}
