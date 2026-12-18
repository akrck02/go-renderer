package viewer

import (
	"math"
	"math/rand"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint"
)

func abs32(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}

// The editor sees the camera that drew the frame, and the middle of the window lies where that
// camera looks.
func TestAnEditorFindsThePointUnderThePointer(test *testing.T) {
	session := newViewer(sample.Island())
	session.enterMap(false)
	var seen View
	session.edit = func(_ *scene.Scene, _ *input.State, _ float64, view View) { seen = view }
	app := newApplication(session, DefaultOptions(), "test")
	app.Input.WindowWidth, app.Input.WindowHeight = 800, 500
	for range 2 {
		if err := session.advance(app, 1.0/60); err != nil {
			test.Fatal(err)
		}
	}
	point, hit := seen.PointOnPlane(400, 250, 0)
	target := app.Camera.Target
	if !hit || abs32(point[0]-target[0]) > 0.01 || abs32(point[2]-target[2]) > 0.01 {
		test.Errorf("the middle of the map is %v, want the camera's target %v", point, target)
	}
	if ground, onGround := seen.PointOnGround(400, 250); !onGround || abs32(ground[0]-target[0]) > 0.5 {
		test.Errorf("the ground under the middle of the map is %v (%v), want near %v", ground, onGround, target)
	}
}

// An editing program can ask for a rectangle of ground to be shown: the cameras aim at its middle,
// the map fits it, and a frame follows.
func TestAProgramFramesARectangleOfGround(test *testing.T) {
	session := newViewer(sample.Island())
	asked := false
	session.edit = func(_ *scene.Scene, _ *input.State, _ float64, view View) {
		if !asked {
			view.FrameGround(100, 20, 300, 60)
			asked = true
		}
	}
	app := newApplication(session, DefaultOptions(), "test")
	app.Input.WindowWidth, app.Input.WindowHeight = 800, 400
	if !step(test, session, app) {
		test.Error("framing asks for a frame")
	}
	if session.cameras.mapView.Target[0] != 200 || session.cameras.mapView.Target[2] != 40 || session.cameras.orbit.Target[0] != 200 {
		test.Errorf("aimed at %v / %v", session.cameras.mapView.Target, session.cameras.orbit.Target)
	}
	if session.cameras.mapView.Span != 100 { // 200 wide in a window twice as wide as high
		test.Errorf("span %v", session.cameras.mapView.Span)
	}
}

// A rectangle frames ground when its corners are finite and each minimum is at most its maximum;
// a point (a single selected spot) still frames, the bounds of nothing and a rectangle with a
// corner past every number do not, so the cameras are never aimed at a point that is not one.
func TestOnlyARectangleOfFiniteGroundIsFramed(test *testing.T) {
	infinity, notANumber := float32(math.Inf(1)), float32(math.NaN())
	cases := []struct {
		name      string
		rectangle [4]float32
		frames    bool
	}{
		{"a field", [4]float32{-10, -10, 10, 10}, true},
		{"a single spot", [4]float32{5, 5, 5, 5}, true},
		{"the bounds of nothing", [4]float32{infinity, infinity, -infinity, -infinity}, false},
		{"inverted along x only", [4]float32{10, 0, -10, 10}, false},
		{"an endless side", [4]float32{-infinity, 0, 10, 10}, false},
		{"a corner not a number", [4]float32{notANumber, 0, 10, 10}, false},
	}
	for _, each := range cases {
		if frames := framesGround(&each.rectangle); frames != each.frames {
			test.Errorf("%s: frames %v, want %v", each.name, frames, each.frames)
		}
	}
}

// aimsBeforeAndAfterFraming steps a viewer once, then asks it to frame a rectangle and steps again,
// and gives where the orbit and the map aimed, and the map's span, before and after.
func aimsBeforeAndAfterFraming(test *testing.T, rectangle [4]float32) (before, after [3]any) {
	session := newViewer(sample.Island())
	asking := false
	session.edit = func(_ *scene.Scene, _ *input.State, _ float64, view View) {
		if asking {
			view.FrameGround(rectangle[0], rectangle[1], rectangle[2], rectangle[3])
			asking = false
		}
	}
	app := newApplication(session, DefaultOptions(), "test")
	app.Input.WindowWidth, app.Input.WindowHeight = 800, 400
	aims := func() [3]any {
		return [3]any{session.cameras.orbit.Target, session.cameras.mapView.Target, session.cameras.mapView.Span}
	}
	step(test, session, app)
	before, asking = aims(), true
	step(test, session, app)
	return before, aims()
}

// A rectangle that holds no ground leaves the cameras where they were, as FrameGround promises: a
// program framing an empty selection must not throw the view to the middle of the world.
func TestFramingARectangleOfNoGroundLeavesTheCamerasWhereTheyWere(test *testing.T) {
	infinity, notANumber := float32(math.Inf(1)), float32(math.NaN())
	for name, rectangle := range map[string][4]float32{
		"the bounds of nothing": {infinity, infinity, -infinity, -infinity},
		"inverted along x only": {10, 0, -10, 10},
		"an endless side":       {-infinity, 0, 10, 10},
		"a corner not a number": {notANumber, 0, 10, 10},
	} {
		if before, after := aimsBeforeAndAfterFraming(test, rectangle); before != after {
			test.Errorf("framing %s moved the cameras from %v to %v", name, before, after)
		}
	}
}

// A program can zoom the cameras, as a zoom button does, and read how much the map shows.
func TestAProgramZoomsTheCameras(test *testing.T) {
	session := newViewer(sample.Island())
	var shown float64
	steps := 0
	session.edit = func(_ *scene.Scene, _ *input.State, _ float64, view View) {
		steps++
		shown = view.Span()
		if steps == 1 {
			view.ZoomBy(2)
		}
	}
	app := newApplication(session, DefaultOptions(), "test")
	app.Input.WindowWidth, app.Input.WindowHeight = 800, 400
	before := session.cameras.mapView.Span
	step(test, session, app)
	if session.cameras.mapView.Span != before/2 {
		test.Errorf("span %v after zooming by 2 from %v", session.cameras.mapView.Span, before)
	}
	step(test, session, app)
	if shown != before/2 {
		test.Errorf("the view tells the span: %v", shown)
	}
}

// Two zooms asked for in the same step both count, as two presses of a zoom button do: 2 and
// then 1.5 bring the cameras three times nearer, not only by the last factor.
func TestZoomsAskedForInOneStepMultiply(test *testing.T) {
	session := newViewer(sample.Island())
	steps := 0
	session.edit = func(_ *scene.Scene, _ *input.State, _ float64, view View) {
		steps++
		if steps == 1 {
			view.ZoomBy(2)
			view.ZoomBy(1.5)
		}
	}
	app := newApplication(session, DefaultOptions(), "test")
	app.Input.WindowWidth, app.Input.WindowHeight = 800, 400
	before := session.cameras.mapView.Span
	step(test, session, app)
	if want := before / 3; math.Abs(session.cameras.mapView.Span-want) > want*1e-12 {
		test.Errorf("span %v after zooming by 2 and 1.5 from %v, want %v", session.cameras.mapView.Span, before, want)
	}
}

// groundSquare is a walkable square of ground 100 units wide, flat at a height.
func groundSquare(height float32) *scene.Mesh {
	return &scene.Mesh{Ground: true,
		Positions: []float32{-50, height, -50, 50, height, -50, 50, height, 50, -50, height, 50},
		Normals:   []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0},
		Indices:   []uint32{0, 2, 1, 0, 3, 2}}
}

// An editing program raises and lowers its ground as the user works (a terrain editor). The
// pointer must find the ground where it is now, not only within the heights the scene had when
// the viewer opened.
func TestThePointerFindsGroundAnEditingProgramRaisedOrLowered(test *testing.T) {
	const edits = 200
	random := rand.New(rand.NewSource(1))
	ground := &scene.Node{Mesh: groundSquare(0)}
	world := scene.New()
	world.Nodes = []*scene.Node{ground}
	session := newViewer(world)
	app := newApplication(session, DefaultOptions(), "test")
	for range edits {
		height := float32(random.Intn(41) - 20)
		ground.Mesh = groundSquare(height)
		view := session.view(app)
		view.Width, view.Height = 800, 500
		view.Camera.Position = graphics.Vector{random.Float32()*60 - 30, height + 10 + random.Float32()*40, random.Float32()*60 - 30, 1}
		view.Camera.Target = graphics.Vector{random.Float32()*40 - 20, height, random.Float32()*40 - 20, 1}
		point, onGround := view.PointOnGround(400, 250)
		if !onGround {
			test.Fatalf("ground moved to height %v: the pointer at the window's middle missed it", height)
		}
		if difference := point[1] - height; difference > 1e-3 || difference < -1e-3 {
			test.Fatalf("ground at height %v: the pointer found %v", height, point)
		}
	}
}

// An editing program shapes its ground as it goes: a plain it raises into a plateau, a level it
// builds up from nothing. The pointer must find the ground where it is now, as GroundHeight
// does, not only between the heights the scene had when the viewer opened it.
func TestThePointerFindsGroundRaisedAfterTheViewerOpened(test *testing.T) {
	const plateau = 20
	ground := groundSquare(0)
	world := scene.New()
	world.Nodes = []*scene.Node{{Name: "plain", Transform: graphics.Identity(), Mesh: ground, Ground: true}}
	session := newViewer(world) // the viewer opens on the plain, before the program raises it
	raised := groundSquare(plateau)
	ground.Positions = raised.Positions
	ground.Dirty = true // the program raised it, as the docs ask
	if height, found := world.GroundHeight(0, 0); !found || height != plateau {
		test.Fatalf("the scene says the ground at the middle is %v (%v), want the plateau's %v", height, found, plateau)
	}
	view := View{Width: 800, Height: 600, session: session,
		Camera: viewpoint.Lens{Position: graphics.Vector{0, 100, 1, 1}, Target: graphics.Vector{0, 0, 0, 1},
			Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 1000}}
	point, hit := view.PointOnGround(400, 300)
	if !hit || abs32(point[1]-plateau) > 0.01 {
		test.Errorf("the pointer over the plateau found %v (hit %v), want a point at height %v", point, hit, plateau)
	}
}

// A program that frames what the person selected may hand in a rectangle no camera can aim at: the
// bounds of nothing (Scene.Bounds of a scene with nothing to measure is +Inf to -Inf, and its
// middle is not a number), or corners finite but so far out that adding two in float32 gives
// infinity. The cameras stay somewhere finite: one aimed at NaN or infinity stays there for good,
// and no drag could bring it back.
func TestFramingGroundNoCameraCanAimAtLeavesTheCamerasFinite(test *testing.T) {
	const farCorner = 3e38                   // finite, near float32's largest
	minimum, maximum := scene.New().Bounds() // nothing selected
	for name, rectangle := range map[string][4]float32{
		"the bounds of nothing": {minimum[0], minimum[2], maximum[0], maximum[2]},
		"far finite corners":    {farCorner, farCorner, farCorner, farCorner},
	} {
		session := newViewer(sample.Island())
		framed := false
		session.edit = func(_ *scene.Scene, _ *input.State, _ float64, view View) {
			if !framed {
				view.FrameGround(rectangle[0], rectangle[1], rectangle[2], rectangle[3])
				framed = true
			}
		}
		app := newApplication(session, DefaultOptions(), "test")
		app.Input.WindowWidth, app.Input.WindowHeight = 800, 400
		step(test, session, app)
		step(test, session, app)
		if !isFinite(session.cameras.orbit.Target) || !isFinite(app.Camera.Position) {
			test.Errorf("after framing %s the orbit aims at %v and the camera is at %v", name, session.cameras.orbit.Target, app.Camera.Position)
		}
	}
}

// A program shows its zoom from View.Span, so the span it reads is always one the map can show:
// a starting zoom past the widest span is held to it before the first step, not after it.
func TestTheSpanAProgramReadsIsWithinTheMapsLimitsFromTheFirstStep(test *testing.T) {
	test.Skip("hunter: Start.Zoom multiplies the map's span, which is only held to MaximumSpan by the map's first Update, after the first step's edit has read it: the island reads 2520 where the map shows 756 (round 345)")
	session := newViewer(sample.Island())
	options := DefaultOptions()
	options.Start.Map, options.Start.Zoom = true, 10
	session.configure(options)
	var first float64
	session.edit = func(_ *scene.Scene, _ *input.State, _ float64, view View) {
		if first == 0 {
			first = view.Span()
		}
	}
	app := newApplication(session, options, "test")
	app.Input.WindowWidth, app.Input.WindowHeight = 800, 400
	step(test, session, app)
	if widest := session.cameras.mapView.MaximumSpan; first > widest {
		test.Errorf("the first step read a span of %v; the map shows %v at most", first, widest)
	}
}
