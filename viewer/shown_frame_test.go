package viewer

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Hunter q, round 104: the frame the viewer shows, kept by value with a flag for "none yet"
// (cfacf92), where a nil pointer said it before.

// The first frame is drawn even when what it is drawn from equals a frame kept by value before
// any was shown (a window of no size yet, a camera and an environment all zero): "none shown" is
// not "the zero frame shown".
func TestTheFirstFrameIsDrawnEvenWhenItIsTheZeroFrame(test *testing.T) {
	session, app := newOnDemandSession(test)
	app.Camera = viewpoint.Lens{}
	session.world.Environment = scene.Environment{}
	session.shadowsEnabled = false
	app.Input.FramebufferWidth, app.Input.FramebufferHeight = 0, 0
	if app.Unchanged(app) {
		test.Fatal("the first frame, drawn from all zeros, was taken for the one already shown")
	}
	if !app.Unchanged(app) {
		test.Error("the same frame again is not taken for the one shown")
	}
}

// A frame is drawn again when the window's size, the camera, the light or the shadows change,
// or a notice shows, and not otherwise.
func TestAFrameIsDrawnAgainOnlyWhenWhatItShowsChanges(test *testing.T) {
	session, app := newOnDemandSession(test)
	app.Unchanged(app)
	changes := []struct {
		name   string
		change func()
	}{
		{"the window's size", func() { app.Input.FramebufferWidth++ }},
		{"the camera", func() { app.Camera.Position[0]++ }},
		{"the light", func() { session.world.Environment.SunDirection = graphics.Vector{0, 1, 0, 0} }},
		{"the shadows", func() { session.shadowsEnabled = !session.shadowsEnabled }},
	}
	for _, check := range changes {
		if !app.Unchanged(app) {
			test.Fatalf("before %s changed, a still frame was drawn again", check.name)
		}
		check.change()
		if app.Unchanged(app) {
			test.Errorf("a change of %s was taken for the frame shown", check.name)
		}
	}
	session.world.Overlay.AddNotice("anchor", "A boat came in", graphics.Vector{})
	if app.Unchanged(app) || app.Unchanged(app) {
		test.Error("a frame with a notice showing was taken for the one shown")
	}
}
