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
	orbit          *camera.Orbit
	walk           *camera.Walk
	walking        bool
	mapView        *camera.Map
	onMap          bool // showing the map (top or isometric view) instead of the orbit
	fog            fogControl
	sceneSize      float32
	walkLimits     [2]float32 // slowest and fastest walking speed [ and ] reach
	sun            sunControl
	started        time.Time
	savedScale     float32 // vertical exaggeration to restore when leaving walk mode
	shadowsEnabled bool
	benchmark      *benchmark
	update         UpdateFunc
	edit           EditFunc
	lowest         float32 // the scene's lowest and highest true heights, for finding the ground
	highest        float32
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
		session.orbit.Target[0], session.orbit.Target[2] = options.LookAt[0], options.LookAt[1]
	}
	session.mapView.Target = session.orbit.Target
	if options.Walking {
		session.toggleWalking()
		session.placeWalker(options)
	}
	if options.Map || options.Isometric {
		session.enterMap(options.Isometric)
		session.mapView.Span *= zoomOrOne(options.Zoom)
	}
	session.orbit.Distance *= zoomOrOne(options.Zoom)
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
		lowest: minimum[1], highest: maximum[1],
		fog: newFogControl(&world.Environment), sun: newSunControl(&world.Environment)}
	session.orbit = newOrbitFor(world, center, size)
	session.walk = newWalkFor(world, center, size)
	session.walkLimits = walkingSpeedLimits(size, session.walk.Speed)
	session.mapView = newMapFor(world, center, size)
	return session
}

func newOrbitFor(world *scene.Scene, center graphics.Vector, size float32) *camera.Orbit {
	orbit := camera.NewOrbit(center, size*1.1)
	orbit.MaximumDistance = float64(size) * 3
	orbit.Ground = world.GroundHeight
	return orbit
}

func newMapFor(world *scene.Scene, center graphics.Vector, size float32) *camera.Map {
	view := camera.NewMap(center, size*1.05)
	view.Ground = world.GroundHeight
	return view
}

func newWalkFor(world *scene.Scene, center graphics.Vector, size float32) *camera.Walk {
	walk := camera.NewWalk(center[0], center[2], size*0.00004, size*0.00075)
	walk.Ground = world.GroundHeight
	walk.Blocked = func(x, z float32) bool { return isUnderWater(world, x, z) }
	return walk
}

// isUnderWater reports whether a point has no ground or lies below the water level.
func isUnderWater(world *scene.Scene, x, z float32) bool {
	height, found := world.GroundHeight(x, z)
	if !found {
		return true
	}
	return world.Environment.Water != nil && height <= world.Environment.Water.LevelAt(x, z)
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
	session.syncVerticalScale()
	session.moveCamera(app, state, seconds)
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

// moveCamera lets the camera of the current mode follow the input.
func (session *viewer) moveCamera(app *window.Application, state *input.State, seconds float64) {
	if session.onMap {
		session.mapView.Update(state, seconds, &app.Camera)
		return
	}
	app.Camera.OrthographicHeight = 0
	app.Camera.Far = session.sceneSize * 12
	if session.walking {
		session.walk.Update(state, seconds, &app.Camera)
		app.Camera.Near = session.walk.EyeHeight * 0.1
	} else {
		session.orbit.Update(state, seconds, &app.Camera)
		app.Camera.Near = float32(math.Max(float64(session.sceneSize)*0.00002, session.orbit.Distance*0.002))
	}
}

func (session *viewer) handleShortcuts(state *input.State, seconds float64) {
	environment := &session.world.Environment
	if state.Pressed(input.KeyTab) {
		session.leaveMap()
		session.toggleWalking()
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

// toggleWalking switches between the orbit camera and walking; walking uses true heights.
func (session *viewer) toggleWalking() {
	environment := &session.world.Environment
	session.walking = !session.walking
	if !session.walking {
		// the orbit looks where the walker stands, the way it faced; its target's height is the
		// orbit's own to find on the ground, never below zero
		environment.VerticalScale = session.savedScale
		session.orbit.Target[0], session.orbit.Target[2] = session.walk.X, session.walk.Z
		session.orbit.Yaw = math.Pi - session.walk.Yaw
		return
	}
	session.savedScale = environment.EffectiveVerticalScale()
	environment.VerticalScale = 1
	session.walk.X, session.walk.Z = session.orbit.Target[0], session.orbit.Target[2]
	session.walk.Yaw = math.Pi - session.orbit.Yaw
}

// switchMapView goes from the orbit (or walking) to the map seen from straight above, then to the
// isometric view, then back to the orbit.
func (session *viewer) switchMapView() {
	switch {
	case !session.onMap:
		if session.walking {
			session.toggleWalking()
		}
		session.enterMap(false)
	case !session.mapView.Isometric:
		session.mapView.Isometric = true
	default:
		session.leaveMap()
	}
}

// enterMap shows the map centred where the orbit looks. Fog is lifted: seen from high above
// without perspective, it would hide the whole map.
func (session *viewer) enterMap(isometric bool) {
	if session.onMap {
		session.mapView.Isometric = isometric
		return
	}
	session.onMap, session.mapView.Isometric = true, isometric
	session.mapView.Target = session.orbit.Target
	session.fog.liftForMap(&session.world.Environment)
}

// leaveMap goes back to the orbit, centred where the map was, with the fog it had.
func (session *viewer) leaveMap() {
	if !session.onMap {
		return
	}
	session.onMap = false
	session.orbit.Target[0], session.orbit.Target[2] = session.mapView.Target[0], session.mapView.Target[2]
	session.fog.restoreAfterMap(&session.world.Environment)
}

// placeWalker applies the walking options: where the walker faces, looks and how tall it is.
func (session *viewer) placeWalker(options Start) {
	if !math.IsNaN(options.HeadingDegrees) {
		session.walk.Yaw = options.HeadingDegrees * math.Pi / 180
	}
	session.walk.Pitch = options.PitchDegrees * math.Pi / 180
	if options.EyeHeight > 0 {
		session.walk.EyeHeight = float32(options.EyeHeight)
	}
	if options.WalkSpeed > 0 {
		session.walk.Speed = float32(options.WalkSpeed)
	}
	session.walkLimits = walkingSpeedLimits(session.sceneSize, session.walk.Speed)
}

// walkingSpeedLimits keeps [ and ] within a range around both the scene's size and the speed walking starts at, so
// a scene measured in large units (a few hundred metres in kilometres) can still be walked at a person's pace.
func walkingSpeedLimits(sceneSize, start float32) [2]float32 {
	return [2]float32{min(sceneSize*0.00002, start/20), max(sceneSize*0.02, start*20)}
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
	session.walk.Speed = min(max(session.walk.Speed*factor, session.walkLimits[0]), session.walkLimits[1])
	notice := fmt.Sprintf("Walking at %.4g units a second (shift: ×%.0f)", session.walk.Speed, session.walk.RunFactor)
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
	if session.walking || growing == shrinking {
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

// syncVerticalScale tells the controllers the current exaggeration so they follow the drawn ground.
func (session *viewer) syncVerticalScale() {
	scale := session.world.Environment.EffectiveVerticalScale()
	session.orbit.VerticalScale, session.walk.VerticalScale, session.mapView.VerticalScale = scale, scale, scale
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
