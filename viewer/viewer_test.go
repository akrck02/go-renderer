package viewer

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"golang.org/x/image/font/gofont/gomonobold"
)

func isFinite(vector graphics.Vector) bool {
	for _, value := range vector {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return false
		}
	}
	return true
}

// cameraAfter runs a step of a session and gives its camera.
func cameraAfter(test *testing.T, world *scene.Scene, seconds float64, keys ...input.Key) (graphics.Vector, graphics.Vector) {
	test.Helper()
	session := newViewer(world)
	app := newApplication(session, DefaultOptions(), "test")
	app.Input.FramebufferWidth, app.Input.FramebufferHeight = 800, 500
	for _, key := range keys {
		app.Input.Feed().SetKey(key, true)
	}
	if err := session.advance(app, seconds); err != nil {
		test.Fatal(err)
	}
	return app.Camera.Position, app.Camera.Target
}

func TestAnEmptySceneOpensWithAFiniteCamera(test *testing.T) {
	position, target := cameraAfter(test, scene.New(), 1.0/60)
	if !isFinite(position) || !isFinite(target) {
		test.Fatalf("the camera is at %v looking at %v", position, target)
	}
}

// A scene with one vertex that is not a number (a broken export, a glTF buffer of NaN) is framed
// by its other vertices: math.Min and math.Max carry the NaN into the scene's bounds, the size
// and centre the cameras start from are NaN, and the visor's capture of such a .glb never ends
// under Mesa's llvmpipe, stuck in the first draw.
func TestASceneWithOneVertexThatIsNotANumberIsFramedByTheOthers(test *testing.T) {
	notANumber := float32(math.NaN())
	world := scene.New()
	world.Nodes = []*scene.Node{
		{Transform: graphics.Identity(), Mesh: &scene.Mesh{Positions: []float32{0, 0, 0, 20, 0, 0, 0, 0, 20}}},
		{Transform: graphics.Identity(), Mesh: &scene.Mesh{Positions: []float32{0, 0, 0, notANumber, 0, 0, 0, 0, 10}}},
	}
	session := newViewer(world)
	if math.IsNaN(float64(session.sceneSize)) || math.IsNaN(float64(session.cameras.orbit.Target[0])) || math.IsNaN(session.cameras.orbit.Distance) {
		test.Errorf("the scene is framed with size %v, around %v at %v", session.sceneSize, session.cameras.orbit.Target, session.cameras.orbit.Distance)
	}
}

func TestASimulationOrABenchmarkDrawsEveryFrame(test *testing.T) {
	session := newViewer(sample.Island())
	session.update = func(*scene.Scene, *input.State, float64) {}
	if newApplication(session, DefaultOptions(), "test").DrawOnDemand {
		test.Error("a simulation keeps drawing")
	}
	options := DefaultOptions()
	options.Measure.BenchmarkFrames = 10
	if newApplication(newViewer(sample.Island()), options, "test").DrawOnDemand {
		test.Error("a benchmark keeps drawing")
	}
	options = DefaultOptions()
	options.Rendering.Continuous = true
	if newApplication(newViewer(sample.Island()), options, "test").DrawOnDemand {
		test.Error("-continuous keeps drawing")
	}
}

func TestAnEditorStillDrawsOnDemand(test *testing.T) {
	session := newViewer(sample.Island())
	session.edit = func(*scene.Scene, *input.State, float64, View) {}
	app := newApplication(session, DefaultOptions(), "test")
	if !app.DrawOnDemand {
		test.Error("an editor changes only with input, so it draws on demand")
	}
	if app.Unchanged != nil {
		test.Error("an editor changes its own drawing, which the viewer cannot compare")
	}
}

// The options' fonts reach the session, which hands them to the renderer it makes.
func TestTheOptionsFontsAreTheSessions(test *testing.T) {
	session := newViewer(scene.New())
	options := DefaultOptions()
	options.Rendering.Fonts = overlay.Fonts{Display: gomonobold.TTF}
	session.configure(options)
	if len(session.fonts.Display) != len(gomonobold.TTF) {
		test.Fatalf("the session draws with %d bytes of display font, want the options' %d", len(session.fonts.Display), len(gomonobold.TTF))
	}
}
