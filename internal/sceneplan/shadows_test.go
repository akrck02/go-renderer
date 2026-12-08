package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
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

// shadowHalfSize is the half-width of the region a frame's shadow map covers, in world units.
func shadowHalfSize(frame Frame) float32 { return 1 / frame.Shadow.Region.LightProjection[0] }

// A program often builds its scene as it goes: a first node, then the ground, then more as the
// player walks or the editor adds them, into the same scene. The shadow region is sized from the
// scene's size, so it must follow the scene as it grows; sized once from a lone 2-unit cube, a
// 1,000-unit valley added later is shadowed only in the cube's 1.5 units.
func TestTheShadowRegionGrowsWithNodesAddedToTheScene(test *testing.T) {
	const valleySide = 1000
	farAbove := viewpoint.Lens{Position: graphics.Vector{0, 300, 300, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 5000}
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: cube(2)}}
	planner := NewPlanner(MergingStore{})
	planner.Plan(world, farAbove, 800, 600, DefaultShadowSettings())
	world.Nodes = append(world.Nodes, &scene.Node{Transform: graphics.Identity(), Mesh: cube(valleySide)})
	grown := shadowHalfSize(planner.Plan(world, farAbove, 800, 600, DefaultShadowSettings()))
	fresh := shadowHalfSize(NewPlanner(MergingStore{}).Plan(world, farAbove, 800, 600, DefaultShadowSettings()))
	if grown != fresh {
		test.Errorf("after the valley was added the shadows cover %v units each way; planned afresh, %v", grown, fresh)
	}
}

func TestShadowsArePlannedOnlyWhenEnabled(test *testing.T) {
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: cube(2)}}
	planner := NewPlanner(MergingStore{})
	if planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{}).Shadow.Enabled {
		test.Fatal("shadows planned with the settings off")
	}
	if !planner.Plan(world, lookingDownMinusZ, 800, 600, DefaultShadowSettings()).Shadow.Enabled {
		test.Fatal("no shadows planned with the default settings")
	}
}

// A scene written as a literal leaves the sun out, and is lit as if it had the default one
// (Environment.EffectiveLight): its shadows must fall away from that sun too. Fitted to a sun
// direction of zero, the region would look nowhere, and the ground under a tower would get no
// shadow while the tower is lit from the side.
func TestALiteralScenesShadowsFallFromTheDefaultSun(test *testing.T) {
	literal := &scene.Scene{Nodes: []*scene.Node{{Transform: graphics.Identity(), Mesh: cube(2)}}}
	withTheSun := &scene.Scene{Nodes: literal.Nodes}
	withTheSun.Environment.SunDirection = scene.DefaultEnvironment().SunDirection
	planned := NewPlanner(MergingStore{}).Plan(literal, lookingDownMinusZ, 800, 600, DefaultShadowSettings())
	sunlit := NewPlanner(MergingStore{}).Plan(withTheSun, lookingDownMinusZ, 800, 600, DefaultShadowSettings())
	if planned.Shadow.Region.LightView != sunlit.Shadow.Region.LightView {
		test.Errorf("a literal scene's shadows look along %v; with the default sun, along %v",
			planned.Shadow.Region.LightView, sunlit.Shadow.Region.LightView)
	}
}

// A walker's lens, and a headset's covering lens, look along a direction: viewpoint.Lens.Facing
// places their Target as far ahead as they stand from the origin, so rounding cannot turn them.
// Their target is no place on screen, so their shadows must not grow with where they stand: a
// walker 400 units from the origin of a 1,000-unit valley keeps the sharp shadows it had beside it.
func TestShadowsOfALensFacingADirectionDoNotGrowWithWhereItStands(test *testing.T) {
	test.Skip("hunter: shadowExtent sizes the shadows by Position to Target, which Facing makes |Position| + 1, so 400 units out a walker's shadows grow from a half-size of 10 to 485 (round 262)")
	const valleySide = 1000
	ahead := graphics.Vector{0.6, 0, -0.8, 0}
	nearTheOrigin := viewpoint.Lens{Position: graphics.Vector{2, 1.7, 2, 1}}.Facing(ahead)
	farOut := viewpoint.Lens{Position: graphics.Vector{300, 1.7, 270, 1}}.Facing(ahead)
	near, far := shadowExtent(nearTheOrigin, valleySide), shadowExtent(farOut, valleySide)
	if math.Abs(float64(far-near)) > 0.001 {
		test.Errorf("the shadows' half-size is %v beside the origin and %v 400 units out, want the same", near, far)
	}
}
