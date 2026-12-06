// Package viewer is an interactive explorer for a scene.Scene: orbit and walking cameras, sun,
// fog, shadows and vertical exaggeration controls, headless captures and benchmarks. Programs pass
// an optional update function, called at every fixed step, to change the scene while it is shown
// (a simulation, for example); the viewer itself knows nothing about what changes it.
//
// Controls: left drag rotates, right drag pans, scroll zooms (orbit camera). Tab switches to
// walking on the ground: WASD or the up and down arrows move, the left and right arrows turn, the
// mouse looks while a button is held, shift runs, [ and ] change the walking speed. J/L turn the sun, I/K raise or lower it (below the horizon it is night), N jumps between
// day and night, Z/X change the vertical exaggeration, F toggles fog, O toggles shadows. M switches
// to a map: the ground from straight above without perspective, then an isometric view, then back;
// on the map a left or right drag moves it, scroll zooms and Q/E turn it a quarter.
package viewer

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"time"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/metal"
	"github.com/akrck02/go-renderer/opengl"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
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
	fixedTime      float64     // seconds every frame is drawn at; NaN = the real time
	shown          drawnFrame  // what the window shows, when drawing on demand
	anyShown       bool        // whether a frame was shown yet: shown means nothing before
	framing        *[4]float32 // a rectangle of ground the program asked to show (View.FrameGround)
	zooming        float64     // how much nearer the program asked the cameras to come (View.ZoomBy); 0 = no change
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
// viewer's own controls; view tells where the camera that drew the last frame was, so the program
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
	if options.Backend.usesMetal() {
		err := runMetal(session, app)
		if !errors.Is(err, metal.Unavailable) || options.Backend == Metal {
			return err
		}
		session.world.Overlay.AddNotice(fallbackIcon, "Drawing through OpenGL: "+err.Error(), graphics.Vector{})
		app.Input = input.NewState()
	}
	return runOpenGL(session, app)
}

// configure applies the options that do not need a window: where the view starts, how frames are
// drawn, what is measured.
func (session *viewer) configure(options Options) {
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
		session.cameras.mapView.Span *= zoomOrOne(options.Zoom)
	}
	session.cameras.orbit.Distance *= zoomOrOne(options.Zoom)
	session.sun.place(&session.world.Environment, options.SunAzimuthDegrees, options.SunElevationDegrees)
	if options.Night {
		session.sun.toggleNight(&session.world.Environment)
	}
}

// runOpenGL shows the session through OpenGL.
func runOpenGL(session *viewer, app *window.Application) error {
	session.makeRenderer = func() (sceneDrawer, error) {
		renderer, err := opengl.NewSceneRenderer(session.fonts)
		if err != nil {
			return nil, err
		}
		return openGLScene{renderer}, nil
	}
	return (&opengl.Window{}).Run(app)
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
	session := &viewer{world: world, sceneSize: size, started: time.Now(), fixedTime: math.NaN(),
		fog: newFogControl(&world.Environment), sun: newSunControl(&world.Environment)}
	session.cameras = newCameraModes(world, center, size)
	return session
}

func (session *viewer) configureFrustum(view *camera.Lens) {
	view.FieldOfViewRadians = 0.73
	view.Far = session.sceneSize * 12
	view.Near = session.sceneSize * 0.0002
}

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
	session.cameras.followVerticalScale(session.world.Environment.EffectiveVerticalScale())
	session.cameras.move(&app.Camera, state, seconds)
	if session.stillChanging(app, before) {
		app.Input.RequestFrame(0)
	}
	return nil
}

// viewState is what a frame of the viewer shows besides the scene's own animation: when it
// changes during a step, the next step follows at once.
type viewState struct {
	camera      camera.Lens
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
// for a scene nothing else changes: the water and clouds stand still between the frames drawn.
func (session *viewer) unchanged(app *window.Application) bool {
	current := drawnFrame{view: session.snapshot(app), width: app.Input.FramebufferWidth, height: app.Input.FramebufferHeight}
	if session.anyShown && session.shown == current && len(session.world.Overlay.Notices) == 0 {
		return true
	}
	// kept by value: a pointer to it made every frame allocate
	session.shown, session.anyShown = current, true
	return false
}

func (session *viewer) handleShortcuts(state *input.State, seconds float64) {
	environment := &session.world.Environment
	if state.Pressed(input.KeyTab) {
		session.leaveMap()
		session.cameras.toggleWalking(&session.world.Environment)
	}
	if state.Pressed(input.KeyM) {
		session.switchMapView()
	}
	if state.Pressed(input.KeyF) {
		session.fog.toggle(environment, session.sceneSize)
	}
	if state.Pressed(input.KeyO) {
		session.shadowsEnabled = !session.shadowsEnabled
	}
	if state.Pressed(input.KeyN) {
		session.sun.toggleNight(environment)
	}
	session.adjustWalkingSpeed(state)
	session.sun.steer(environment, state, seconds)
	session.adjustVerticalScale(state, seconds)
}

// switchMapView goes from the orbit (or walking) to the map seen from straight above, then to the
// isometric view, then back to the orbit.
func (session *viewer) switchMapView() {
	switch {
	case !session.cameras.onMap:
		if session.cameras.walking {
			session.cameras.toggleWalking(&session.world.Environment)
		}
		session.enterMap(false)
	case !session.cameras.mapView.Isometric:
		session.cameras.mapView.Isometric = true
	default:
		session.leaveMap()
	}
}

// enterMap shows the map centred where the orbit looks. Fog is lifted: seen from high above
// without perspective, it would hide the whole map.
func (session *viewer) enterMap(isometric bool) {
	if session.cameras.enterMap(isometric) {
		session.fog.liftForMap(&session.world.Environment)
	}
}

// leaveMap goes back to the orbit, centred where the map was, with the fog it had.
func (session *viewer) leaveMap() {
	if session.cameras.leaveMap() {
		session.fog.restoreAfterMap(&session.world.Environment)
	}
}

// adjustWalkingSpeed makes walking faster with ] and slower with [, by a factor of 1.5 per press.
func (session *viewer) adjustWalkingSpeed(state *input.State) {
	factor := float32(1)
	if state.Pressed(input.KeyRightBracket) {
		factor = 1.5
	}
	if state.Pressed(input.KeyLeftBracket) {
		factor = 1 / 1.5
	}
	if factor == 1 {
		return
	}
	walk := session.cameras.walk
	walk.Speed = min(max(walk.Speed*factor, session.cameras.walkLimits[0]), session.cameras.walkLimits[1])
	notice := fmt.Sprintf("Walking at %.4g units a second (shift: ×%.0f)", walk.Speed, walk.RunFactor)
	session.world.Overlay.AddNotice(walkingIcon, notice, graphics.Vector{})
}

// The icons of the viewer's notices (Lucide's names).
const (
	walkingIcon  = "footprints"
	fallbackIcon = "triangle-alert"
)

// The range X and Z move the vertical exaggeration within. A program may set any other scale:
// the keys never pull it into the range, they only stop at its ends when they move it.
const (
	smallestKeyedVerticalScale = 1
	largestKeyedVerticalScale  = 8
)

// adjustVerticalScale grows the exaggeration while X is held and shrinks it while Z is, by e
// times a second, up to the keys' range; a scale already past an end is left where it is.
func (session *viewer) adjustVerticalScale(state *input.State, seconds float64) {
	growing, shrinking := state.Down(input.KeyX), state.Down(input.KeyZ)
	if session.cameras.walking || growing == shrinking {
		return
	}
	environment := &session.world.Environment
	scale := float64(environment.EffectiveVerticalScale())
	if growing {
		scale = math.Max(scale, math.Min(largestKeyedVerticalScale, scale*math.Exp(seconds)))
	} else {
		scale = math.Min(scale, math.Max(smallestKeyedVerticalScale, scale*math.Exp(-seconds)))
	}
	environment.VerticalScale = float32(scale)
}

func (session *viewer) draw(app *window.Application) error {
	if session.renderer == nil {
		renderer, err := session.makeRenderer()
		if err != nil {
			return err
		}
		session.renderer = renderer
	}
	width, height := app.Input.FramebufferWidth, app.Input.FramebufferHeight
	if width == 0 || height == 0 {
		width, height = app.Width, app.Height
	}
	settings := drawSettings{shadows: session.shadowsEnabled, overlayScale: overlayScale(app.Input.WindowWidth, app.Width, width),
		profiling: session.benchmark != nil && session.benchmark.timing()}
	statistics := session.renderer.draw(session.world, app.Camera, width, height, session.seconds(), settings)
	if session.benchmark != nil && session.benchmark.record(statistics) {
		session.benchmark.report()
		app.Stop = true
	}
	return nil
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
