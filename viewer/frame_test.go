package viewer

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint"
	"github.com/akrck02/go-renderer/window"
)

func newOnDemandSession(test *testing.T) (*viewer, *window.Application) {
	test.Helper()
	session := newViewer(sample.Island())
	app := newApplication(session, DefaultOptions(), "test")
	if !app.DrawOnDemand || app.Unchanged == nil {
		test.Fatal("a viewer with no update function draws on demand")
	}
	app.Input.FramebufferWidth, app.Input.FramebufferHeight = 800, 500
	return session, app
}

// step runs one update step and says whether it asked for another frame at once.
func step(test *testing.T, session *viewer, app *window.Application) bool {
	test.Helper()
	if err := session.advance(app, 1.0/60); err != nil {
		test.Fatal(err)
	}
	app.Input.Feed().EndFrame()
	_, wanted := app.Input.Feed().TakeFrameRequest()
	return wanted
}

func TestAStillViewAsksForNoFrames(test *testing.T) {
	session, app := newOnDemandSession(test)
	step(test, session, app) // the camera settles into place
	if step(test, session, app) {
		test.Error("nothing moved, yet another frame was asked for")
	}
	if app.Unchanged(app) {
		test.Error("the first frame must be drawn")
	}
	if !app.Unchanged(app) {
		test.Error("the same view again should be skipped")
	}
}

func TestHoldingAKeyKeepsDrawing(test *testing.T) {
	session, app := newOnDemandSession(test)
	step(test, session, app)
	app.Input.Feed().SetKey(input.KeyL, true) // turns the sun
	for frame := range 3 {
		if !step(test, session, app) {
			test.Fatalf("frame %d: a held key should ask for the next frame", frame)
		}
	}
	app.Input.Feed().SetKey(input.KeyL, false)
	step(test, session, app)
	if step(test, session, app) {
		test.Error("once the key is let go and the sun still, frames should stop")
	}
}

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

// A viewer runs an update step, and asks whether the frame changed, on every frame: neither may
// allocate, still or walking, or a window left open fills the garbage collector's work for nothing.
func TestAViewersStepAndItsUnchangedQuestionAllocateNothing(test *testing.T) {
	session, app := newOnDemandSession(test)
	frame := func() {
		if err := session.advance(app, 1.0/60); err != nil {
			test.Fatal(err)
		}
		app.Input.Feed().EndFrame()
		app.Unchanged(app)
	}
	frame() // the ground's index is built once, at the first look
	if allocations := framesAllocations(frame); allocations != 0 {
		test.Errorf("%d still frames allocated %v times, want 0", framesCounted, allocations)
	}
	app.Input.Feed().SetKey(input.KeyW, true)
	frame()
	if allocations := framesAllocations(frame); allocations != 0 {
		test.Errorf("%d frames moving forward allocated %v times, want 0", framesCounted, allocations)
	}
}

// framesCounted are the frames counted together in one run: AllocsPerRun divides what it counts
// by its runs, rounding down, so one frame a run would hide an allocation made every few frames.
const framesCounted = 100

// framesAllocations counts what framesCounted frames allocate, all of them together.
func framesAllocations(frame func()) float64 {
	return testing.AllocsPerRun(3, func() {
		for range framesCounted {
			frame()
		}
	})
}

func TestTheOverlayScaleIsFramebufferPixelsPerWindowPixel(test *testing.T) {
	cases := []struct {
		window, requested, framebuffer int
		want                           float32
	}{
		{800, 800, 1600, 2}, // a dense screen
		{0, 800, 800, 1},    // no window size yet: the size asked for
		{0, 0, 800, 1},      // nothing known
		{800, 800, 0, 1},    // no framebuffer yet
	}
	for _, each := range cases {
		if got := overlayScale(each.window, each.requested, each.framebuffer); got != each.want {
			test.Errorf("overlayScale(%d, %d, %d) = %v, want %v", each.window, each.requested, each.framebuffer, got, each.want)
		}
	}
}

func TestAnHourLongStepWithKeysHeldKeepsTheCameraFinite(test *testing.T) {
	position, target := cameraAfter(test, sample.Island(), 3600, input.KeyPlus, input.KeyLeft, input.KeyUp)
	if !isFinite(position) || !isFinite(target) || position == target {
		test.Fatalf("the camera is at %v looking at %v", position, target)
	}
}

// sizeRecorder is a renderer that draws nothing and keeps the size of each frame it was asked for.
type sizeRecorder struct{ sizes *[][2]int }

func (recorder sizeRecorder) draw(_ *scene.Scene, _ viewpoint.Lens, width, height int, _ float64, _ drawSettings) sceneplan.FrameStatistics {
	*recorder.sizes = append(*recorder.sizes, [2]int{width, height})
	return sceneplan.FrameStatistics{}
}

func (recorder sizeRecorder) shadingError(*scene.Shading) error { return nil }

// A window minimised (its framebuffer 0 by 0, as GLFW reports it) has nothing to draw: the frame
// reaches the renderer at 0 by 0, which draws nothing (the OpenGL and Metal renderers say so),
// and the next frame of the restored window at its own size. Drawn at the window's starting
// size instead, a minimised continuous program renders whole frames no one sees.
func TestAMinimisedWindowsFrameIsDrawnAtNoSize(test *testing.T) {
	session, app := newOnDemandSession(test)
	var sizes [][2]int
	session.renderer = sizeRecorder{&sizes}
	for _, size := range [][2]int{{800, 500}, {0, 0}, {800, 500}} {
		app.Input.FramebufferWidth, app.Input.FramebufferHeight = size[0], size[1]
		if err := session.draw(app); err != nil {
			test.Fatal(err)
		}
	}
	if want := [][2]int{{800, 500}, {0, 0}, {800, 500}}; !slices.Equal(sizes, want) {
		test.Errorf("the frames were drawn at %v; want %v", sizes, want)
	}
}

// Before the window has told its framebuffer's size, a size of 0 is one not known yet: the first
// frames are drawn at the size the program asked for, and the window's own size once it is told.
func TestAFrameBeforeTheWindowsSizeIsKnownIsDrawnAtTheSizeAskedFor(test *testing.T) {
	session, app := newOnDemandSession(test)
	var sizes [][2]int
	session.renderer = sizeRecorder{&sizes}
	app.Width, app.Height = 640, 480
	for _, size := range [][2]int{{0, 0}, {0, 0}, {800, 500}} {
		app.Input.FramebufferWidth, app.Input.FramebufferHeight = size[0], size[1]
		if err := session.draw(app); err != nil {
			test.Fatal(err)
		}
	}
	if want := [][2]int{{640, 480}, {640, 480}, {800, 500}}; !slices.Equal(sizes, want) {
		test.Errorf("the frames were drawn at %v; want %v", sizes, want)
	}
}
