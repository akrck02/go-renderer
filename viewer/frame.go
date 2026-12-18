package viewer

// A frame of the viewer: a step run, whether another must follow or the last one still holds,
// and the drawing with the overlay at the window's scale.

import (
	"math"
	"time"

	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
	"github.com/akrck02/go-renderer/window"
)

// advance runs the program's update and then the viewer's controls. The controls see the input
// without what an interface drawn by the program claimed (input.State.Unclaimed), so dragging a
// slider does not turn the camera and typing a name does not walk.
func (session *viewer) advance(app *window.Application, seconds float64) error {
	before := session.snapshot(app)
	if session.update != nil {
		session.update(session.world, app.Input, seconds)
	}
	if session.edit != nil {
		session.edit(session.world, app.Input, seconds, session.view(app))
		session.applyFraming(app)
		session.applyZoom(app)
	}
	unclaimed := app.Input.Unclaimed()
	state := &unclaimed
	session.world.Overlay.Advance(seconds)
	session.handleShortcuts(state, seconds)
	session.cameras.followVerticalScale(session.world.Environment.Effective().VerticalScale)
	session.cameras.move(&app.Camera, state, seconds)
	if session.stillChanging(app, before) {
		app.Input.RequestFrame(0)
	}
	return nil
}

// viewState is what a frame of the viewer shows besides the scene's own animation: when it
// changes during a step, the next step follows at once.
type viewState struct {
	camera      viewpoint.Lens
	environment scene.Environment
	shadows     bool
}

func (session *viewer) snapshot(app *window.Application) viewState {
	return viewState{camera: app.Camera, environment: session.world.Environment, shadows: session.shadowsEnabled}
}

// stillChanging tells whether the view is moving, so another frame should follow even without
// input: a key or button held (walking, turning the sun), the camera or the light still changing
// (a camera easing to a stop), notices fading.
func (session *viewer) stillChanging(app *window.Application, before viewState) bool {
	return app.Input.AnyHeld() || session.snapshot(app) != before || len(session.world.Overlay.Notices) > 0
}

// drawnFrame is what the last frame shown was drawn from.
type drawnFrame struct {
	view          viewState
	width, height int
}

// unchanged tells whether a frame would look like the last one shown (the pointer moving over the
// window with no button held, say), and otherwise remembers it as the one about to be shown. Only
// for a scene nothing else changes: the shadings and clouds stand still between the frames drawn.
func (session *viewer) unchanged(app *window.Application) bool {
	current := drawnFrame{view: session.snapshot(app), width: app.Input.FramebufferWidth, height: app.Input.FramebufferHeight}
	if session.anyShown && session.shown == current && len(session.world.Overlay.Notices) == 0 {
		return true
	}
	// kept by value: a pointer to it made every frame allocate
	session.shown, session.anyShown = current, true
	return false
}

func (session *viewer) draw(app *window.Application) error {
	if session.renderer == nil {
		renderer, err := session.makeRenderer()
		if err != nil {
			return err
		}
		session.renderer = renderer
	}
	width, height := session.frameSize(app)
	settings := drawSettings{shadows: session.shadowsEnabled, overlayScale: overlayScale(app.Input.WindowWidth, app.Width, width),
		profiling: session.benchmark != nil && session.benchmark.timing()}
	statistics := session.renderer.draw(session.world, app.Camera, width, height, session.seconds(), settings)
	session.reportShadingErrors()
	if session.benchmark != nil && session.benchmark.record(statistics) {
		session.benchmark.report()
		app.Stop = true
	}
	return nil
}

// frameSize is the size to draw the frame at: the framebuffer's. Before the window has told it, a
// framebuffer of 0 is one not known yet, and the frame is drawn at the size asked for; after, it
// is a window minimised, drawn at no size, which the renderers skip.
func (session *viewer) frameSize(app *window.Application) (width, height int) {
	width, height = app.Input.FramebufferWidth, app.Input.FramebufferHeight
	if width > 0 && height > 0 {
		session.sizeKnown = true
	}
	if !session.sizeKnown {
		return app.Width, app.Height
	}
	return width, height
}

// seconds is the time the frame is drawn at: since the session started, or the fixed time.
func (session *viewer) seconds() float64 {
	if !math.IsNaN(session.fixedTime) {
		return session.fixedTime
	}
	return time.Since(session.started).Seconds()
}

// overlayScale is how many framebuffer pixels make one window pixel (2 on a high-density screen),
// so the overlay keeps the same size on any screen.
func overlayScale(windowWidth, requestedWidth, framebufferWidth int) float32 {
	if windowWidth <= 0 {
		windowWidth = requestedWidth
	}
	if windowWidth <= 0 || framebufferWidth <= 0 {
		return 1
	}
	return float32(framebufferWidth) / float32(windowWidth)
}
