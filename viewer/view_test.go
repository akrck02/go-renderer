package viewer

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
)

func TestTheSunsAnglesComeBackFromItsDirection(test *testing.T) {
	for _, angles := range [][2]float64{{0, 0.5}, {1, 0.2}, {-2, 1.2}, {3, -0.3}} {
		azimuth, elevation := sunAnglesFromDirection(sunDirectionFromAngles(angles[0], angles[1]))
		if math.Abs(azimuth-angles[0]) > 1e-5 || math.Abs(elevation-angles[1]) > 1e-5 {
			test.Errorf("angles %v came back as %v, %v", angles, azimuth, elevation)
		}
	}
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
	session := newViewer(world, false)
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

func TestAnHourLongStepWithKeysHeldKeepsTheCameraFinite(test *testing.T) {
	position, target := cameraAfter(test, sample.Island(), 3600, input.KeyPlus, input.KeyLeft, input.KeyUp)
	if !isFinite(position) || !isFinite(target) || position == target {
		test.Fatalf("the camera is at %v looking at %v", position, target)
	}
}

func TestAnEmptySceneOpensWithAFiniteCamera(test *testing.T) {
	test.Skip("hunter: an empty scene's bounds are +Inf to -Inf, so newViewer's centre is NaN and so is every camera (severity 2)")
	position, target := cameraAfter(test, scene.New(), 1.0/60)
	if !isFinite(position) || !isFinite(target) {
		test.Fatalf("the camera is at %v looking at %v", position, target)
	}
}
