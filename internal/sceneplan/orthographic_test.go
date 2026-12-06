package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/viewpoint"
)

// A map camera stands far above the ground whatever it shows: its shadows must follow what is on
// screen, not how far away it stands.
func TestShadowsOfAMapFollowWhatIsOnScreen(test *testing.T) {
	mapCamera := viewpoint.Lens{Position: graphics.Vector{0, 400, 0, 1}, Target: graphics.Vector{3, 0, 4, 1}, OrthographicHeight: 10}
	extent := shadowExtent(mapCamera, 100)
	if extent < 9 || extent > 10 {
		test.Errorf("extent %v for 10 units on screen, want about 9.5", extent)
	}
	if center := shadowCenter(mapCamera, extent); center != mapCamera.Target {
		test.Errorf("shadow box centred on %v, want the middle of the screen %v", center, mapCamera.Target)
	}
	mapCamera.OrthographicHeight = 2
	if closer := shadowExtent(mapCamera, 100); closer >= extent {
		test.Errorf("zooming in from 10 to 2 units should shrink the shadow box (%v, then %v)", extent, closer)
	}
}

func TestAMapCameraSeesEverySizeTheSameFromAnyDistance(test *testing.T) {
	camera := viewpoint.Lens{Position: graphics.Vector{0, 400, 0, 1}, Target: graphics.Vector{0, 0, 0, 1}, Up: graphics.Vector{0, 0, -1, 0},
		OrthographicHeight: 20, Near: 1, Far: 1000}
	view := newViewpoint(camera.ProjectionMatrix(1.6).Multiply(graphics.LookAt(camera.Position, camera.Target, camera.Up)), camera)
	if near, far := view.apparentSize(2, 10), view.apparentSize(2, 800); near != far || near != 0.1 {
		test.Errorf("2 units on a 20-unit screen look %v near and %v far, want 0.1 both", near, far)
	}
}

// A perspective camera's shadows grow with its distance to the target, but never past three
// quarters of the scene nor below a hundredth of it: sharp up close, the whole island from afar.
func TestShadowsOfAPerspectiveCameraStayBetweenAHundredthAndThreeQuartersOfTheScene(test *testing.T) {
	near := viewpoint.Lens{Position: graphics.Vector{0, 0, 0, 1}, Target: graphics.Vector{0, 0, 0.1, 1}}
	middle := viewpoint.Lens{Position: graphics.Vector{0, 0, 0, 1}, Target: graphics.Vector{0, 0, 10, 1}}
	far := viewpoint.Lens{Position: graphics.Vector{0, 0, 0, 1}, Target: graphics.Vector{0, 0, 1000, 1}}
	cases := []struct {
		name string
		lens viewpoint.Lens
		want float32
	}{{"near", near, 1}, {"middle", middle, 12}, {"far", far, 75}}
	for _, current := range cases {
		if got := shadowExtent(current.lens, 100); math.Abs(float64(got-current.want)) > 0.001 {
			test.Errorf("%s camera: extent %v in a scene of 100, want %v", current.name, got, current.want)
		}
	}
}
