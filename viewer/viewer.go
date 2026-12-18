// Package viewer is an interactive explorer for a scene.Scene: orbit and walking cameras, sun,
// fog, shadows and vertical exaggeration controls, headless captures and benchmarks. Programs pass
// an optional update function to change the scene while it is shown (a simulation, for example).
// It is called at every fixed step; the viewer itself knows nothing about what changes it.
//
// Controls: left drag rotates, right drag pans, scroll zooms (orbit camera). Tab switches to
// walking on the ground. There WASD or the up and down arrows move, and the left and right arrows
// turn. The mouse looks while a button is held, shift runs, and [ and ] change the walking speed.
// J/L turn the sun and I/K raise or lower it (below the horizon it is night). N jumps between day
// and night, Z/X change the vertical exaggeration, F toggles fog and O toggles shadows. M switches
// to a map: the ground from straight above without perspective, then an isometric view, then back.
// On the map a left or right drag moves it, scroll zooms and Q/E turn it a quarter.
package viewer

import (
	"math"
	"runtime"
	"time"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
	"github.com/akrck02/go-renderer/window"
)

// viewer holds the state of an exploration session.
type viewer struct {
	world          *scene.Scene
	renderer       sceneDrawer
	makeRenderer   func() (sceneDrawer, error) // set by the backend the session runs on
	fonts          overlay.Fonts               // what the overlay's text is drawn with
	cameras        cameraModes
	fog            fogControl
	sceneSize      float32
	sun            sunControl
	started        time.Time
	shadowsEnabled bool
	benchmark      *benchmark
	update         UpdateFunc
	edit           EditFunc
	fixedTime      float64        // seconds every frame is drawn at; NaN = the real time
	shown          drawnFrame     // what the window shows, when drawing on demand
	anyShown       bool           // whether a frame was shown yet: shown means nothing before
	sizeKnown      bool           // whether the window has told its framebuffer's size yet (frameSize)
	framing        *[4]float32    // a rectangle of ground the program asked to show (View.FrameGround)
	zoom           float64        // how much nearer the program asked the cameras to come (View.ZoomBy); 1 = no change
	shadingReports shadingReports // the shadings whose errors were told (reportShadingErrors)
}

// init keeps the main goroutine on the main thread, where the window system must run; it has to
// happen before main starts, since the goroutine may move to another thread later.
func init() { runtime.LockOSThread() }

// UpdateFunc changes the scene at every fixed step (seconds), before the viewer's own controls;
// state is the keyboard and mouse, for programs that add their own keys.
type UpdateFunc func(world *scene.Scene, state *input.State, step float64)

// Run shows the scene until the window closes (or, for a capture or a benchmark, until it is
// done). update may be nil. It must be called from the main goroutine.
func Run(world *scene.Scene, options Options, title string, update UpdateFunc) error {
	session := newViewer(world)
	session.update = update
	return session.run(options, title)
}

// EditFunc changes the scene in answer to the user, at every step the viewer runs, before the
// viewer's own controls. View tells where the camera that drew the last frame was, so the program
// can find what the pointer is on (View.PointOnPlane, View.PointOnGround).
type EditFunc func(world *scene.Scene, state *input.State, step float64, view View)

// Edit shows the scene like Run, for a program that edits it (a level editor, a floor plan
// designer). Unlike a simulation it changes only when the user does something, so the viewer
// still draws on demand: when input arrives, while a key is held or the camera moves, and when the
// program asks for a frame with input.State.RequestFrame. A program that claims the mouse
// (input.State.ClaimMouse) keeps it from the camera for that step. It must be called from the main
// goroutine.
func Edit(world *scene.Scene, options Options, title string, edit EditFunc) error {
	session := newViewer(world)
	session.edit = edit
	return session.run(options, title)
}

// run applies the options and shows the session until the window closes.
func (session *viewer) run(options Options, title string) error {
	session.configure(options)
	app := newApplication(session, options, title)
	return session.show(app, options.Backend)
}

// configure applies the options that do not need a window: where the view starts, how frames are
// drawn, what is measured.
func (session *viewer) configure(options Options) {
	session.cameras.walk.Blocked = blockedFor(session.world, options.Blocked)
	session.start(options.Start)
	session.fixedTime = options.Rendering.FixedSeconds
	session.shadowsEnabled = !options.Rendering.NoShadows
	session.fonts = options.Rendering.Fonts
	if options.Measure.BenchmarkFrames > 0 {
		session.benchmark = newBenchmark(options.Measure)
	}
}

// start places the view where options say it starts.
func (session *viewer) start(options Start) {
	if options.LookAt != nil {
		session.cameras.orbit.Target[0], session.cameras.orbit.Target[2] = options.LookAt[0], options.LookAt[1]
	}
	session.cameras.mapView.Target = session.cameras.orbit.Target
	if options.Walking {
		session.cameras.toggleWalking(&session.world.Environment)
		session.cameras.placeWalker(options)
	}
	if options.Map || options.Isometric {
		session.enterMap(options.Isometric)
		session.cameras.mapView.SetSpan(session.cameras.mapView.Span * zoomOrOne(options.Zoom))
	}
	session.cameras.orbit.Distance *= zoomOrOne(options.Zoom)
	session.sun.place(&session.world.Environment, options.SunAzimuthDegrees, options.SunElevationDegrees)
	if options.Night {
		session.sun.toggleNight(&session.world.Environment)
	}
}

// zoomOrOne is the zoom, or 1 for a zoom that is not a number above 0: written as !(zoom > 0) so
// that NaN, for which every comparison is false, is taken as no zoom too.
func zoomOrOne(zoom float64) float64 {
	if !(zoom > 0) {
		return 1
	}
	return zoom
}

func newApplication(session *viewer, options Options, title string) *window.Application {
	app := &window.Application{
		Options:   window.Options{Title: title, Width: options.Width, Height: options.Height},
		Callbacks: window.Callbacks{Update: session.advance, Draw: session.draw},
		Input:     input.NewState(),
	}
	if options.Measure.CapturePath != "" {
		app.Kind, app.CapturePath = window.Headless, options.Measure.CapturePath
	}
	// without waiting for the display the GPU keeps its speed, so measurements are steady
	app.DisableVsync = options.Measure.BenchmarkFrames > 0 || options.Rendering.NoVsync
	app.ShowFramesPerSecond = true // with -no-vsync the title shows how fast it really draws
	// a still scene costs nothing while nobody touches it; a simulation or a benchmark draws on
	app.DrawOnDemand = !options.Rendering.Continuous && session.update == nil && options.Measure.BenchmarkFrames == 0
	if app.DrawOnDemand && session.edit == nil {
		// an editor changes the scene and its own drawing, which the view state does not see
		app.Unchanged = session.unchanged
	}
	session.configureFrustum(&app.Camera)
	return app
}

// unmeasuredSceneSize is the size, in scene units, the cameras are fitted to when the scene has
// none to measure (scene.Footprint): an empty scene, a single point, or one past float32's range.
const unmeasuredSceneSize = 10

// newViewer opens a session on a scene, its cameras fitted to the scene's size; Start options,
// walking among them, are applied later by configure.
func newViewer(world *scene.Scene) *viewer {
	minimum, maximum := world.Bounds()
	if minimum[0] > maximum[0] { // an empty scene has no bounds: look at the origin
		minimum, maximum = graphics.Vector{}, graphics.Vector{}
	}
	center, size := scene.Footprint(minimum, maximum)
	if size == 0 {
		size = unmeasuredSceneSize
	}
	session := &viewer{world: world, sceneSize: size, started: time.Now(), fixedTime: math.NaN(), zoom: 1,
		fog: newFogControl(&world.Environment), sun: newSunControl(&world.Environment)}
	session.cameras = newCameraModes(world, center, size)
	return session
}

func (session *viewer) configureFrustum(view *viewpoint.Lens) {
	view.FieldOfViewRadians = 0.73
	view.Far = session.sceneSize * 12
	view.Near = session.sceneSize * 0.0002
}

// The icons of the viewer's notices (Lucide's names).
const (
	walkingIcon  = "footprints"
	fallbackIcon = "triangle-alert"
)
