package gles

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint"
)

// twoEyes are a left and a right view of the sample island, each in its own target, as a
// headset hands them out, and the covering lens to plan them with.
func twoEyes() ([]View, viewpoint.Lens, float32) {
	rig := viewpoint.Rig{Position: graphics.Vector{0, 600, 900, 1}, Scale: 100}
	field := graphics.FieldOfView{LeftRadians: -0.8, RightRadians: 0.8, UpRadians: 0.8, DownRadians: -0.8}
	var poses []graphics.Pose
	var views []View
	for index, side := range []float32{-1, 1} {
		pose := graphics.Pose{Orientation: graphics.IdentityQuaternion(), Position: graphics.Vector{side * 0.032, 1.6, 0, 1}}
		poses = append(poses, pose)
		views = append(views, View{
			Target: Framebuffer(100 + index), X: 0, Y: 0, Width: 640 + index, Height: 480,
			View: rig.EyeView(pose), Projection: graphics.PerspectiveFromFieldOfView(field, 1, 20000),
			Eye: rig.EyePosition(pose),
		})
	}
	covering, aspect := viewpoint.CoveringLens(rig, poses, []graphics.FieldOfView{field, field}, 1, 20000)
	return views, covering, aspect
}

func TestDrawViewsPlansOnceAndDrawsEveryView(test *testing.T) {
	fake := newRecorder()
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	views, covering, aspect := twoEyes()
	renderer.DrawViews(sample.Island(), covering, aspect, views)

	if renderer.plans != 1 {
		test.Fatalf("frames planned = %d, want 1 for both views", renderer.plans)
	}
	drawsIn := map[Framebuffer]int{}
	for _, draw := range fake.draws {
		drawsIn[draw.framebuffer]++
	}
	for _, view := range views {
		if drawsIn[view.Target] == 0 {
			test.Fatalf("nothing was drawn in target %d", view.Target)
		}
	}
	if drawsIn[views[0].Target] != drawsIn[views[1].Target] || len(drawsIn) != 2 {
		test.Fatalf("draws per target = %v, want the same plan in both and nothing elsewhere", drawsIn)
	}
	if len(fake.viewports) != 2 {
		test.Fatalf("viewports = %v, want one per view", fake.viewports)
	}
	for index, viewport := range fake.viewports {
		view := views[index]
		if viewport != (recordedViewport{view.Target, view.X, view.Y, view.Width, view.Height}) {
			test.Fatalf("viewport %d = %+v, want view %+v's", index, viewport, view)
		}
	}
	if len(fake.clears) != 2 {
		test.Fatalf("clears = %v, want one per target", fake.clears)
	}
}

func TestViewsSharingATargetClearItOnce(test *testing.T) {
	fake := newRecorder()
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	views, covering, aspect := twoEyes()
	views[1].Target, views[1].X = views[0].Target, 640 // side by side in one target
	renderer.DrawViews(sample.Island(), covering, aspect, views)
	if len(fake.clears) != 1 {
		test.Fatalf("clears = %v, want one: a second would wipe the first view", fake.clears)
	}
}

func TestLinearOutputLeavesTheGammaOut(test *testing.T) {
	for _, linear := range []bool{false, true} {
		fake := newRecorder()
		renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		renderer.LinearOutput = linear
		views, covering, aspect := twoEyes()
		renderer.DrawViews(sample.Island(), covering, aspect, views)
		exponent, set := fake.float("outputExponent")
		want := float32(1 / 2.2)
		if linear {
			want = 1
		}
		if !set || math.Abs(float64(exponent-want)) > 1e-6 {
			test.Fatalf("linear %v: output exponent = %v (set %v), want %v", linear, exponent, set, want)
		}
	}
}

func TestDrawStillTurnsColoursToTheScreensGamma(test *testing.T) {
	fake := newRecorder()
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Draw(sample.Island(), islandCamera(), 1280, 800)
	if exponent, _ := fake.float("outputExponent"); math.Abs(float64(exponent-1/2.2)) > 1e-6 {
		test.Fatalf("output exponent = %v, want 1/2.2", exponent)
	}
	if len(fake.viewports) == 0 || fake.viewports[0] != (recordedViewport{0, 0, 0, 1280, 800}) {
		test.Fatalf("viewports = %v, want the whole screen first", fake.viewports)
	}
}

func TestNoViewsDrawNothing(test *testing.T) {
	fake := newRecorder()
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.DrawViews(sample.Island(), viewpoint.Lens{}, 1, nil)
	if renderer.plans != 0 || len(fake.draws) != 0 {
		test.Fatalf("planned %d frames and drew %d calls for no views", renderer.plans, len(fake.draws))
	}
}

func TestASeeThroughSceneClearsToNothingSoTheRoomShows(test *testing.T) {
	for _, seeThrough := range []bool{false, true} {
		fake := newRecorder()
		renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		renderer.SeeThrough = seeThrough
		views, covering, aspect := twoEyes()
		renderer.DrawViews(sample.Island(), covering, aspect, views)
		if len(fake.clearColors) == 0 {
			test.Fatalf("see-through %v: nothing was cleared", seeThrough)
		}
		alpha := fake.clearColors[len(fake.clearColors)-1][3]
		if seeThrough && fake.clearColors[len(fake.clearColors)-1] != [4]float32{} {
			test.Errorf("see-through: clear colour %v, want transparent", fake.clearColors[len(fake.clearColors)-1])
		}
		if !seeThrough && alpha != 1 {
			test.Errorf("not see-through: clear alpha %v, want the opaque horizon", alpha)
		}
	}
}

// A headset's eyes draw textured meshes as a screen does, and leave the UV attribute off for
// what is drawn after them.
func TestDrawViewsDrawsTexturedMeshesInEveryEye(test *testing.T) {
	fake, renderer, _ := newTexturedScene(test)
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}}, nil)}
	rig := viewpoint.Rig{Position: graphics.Vector{0, 3, 3, 1}, Scale: 1}
	field := graphics.FieldOfView{LeftRadians: -0.8, RightRadians: 0.8, UpRadians: 0.8, DownRadians: -0.8}
	const downRadians = -0.7 // the eyes look down at the triangle on the ground
	lookingDown := graphics.Pose{Orientation: graphics.Quaternion{X: float32(math.Sin(downRadians / 2)), W: float32(math.Cos(downRadians / 2))}}
	views := []View{
		{Target: 100, Width: 640, Height: 480, View: rig.EyeView(lookingDown), Projection: graphics.PerspectiveFromFieldOfView(field, 0.1, 100), Eye: rig.EyePosition(lookingDown)},
		{Target: 101, Width: 640, Height: 480, View: rig.EyeView(lookingDown), Projection: graphics.PerspectiveFromFieldOfView(field, 0.1, 100), Eye: rig.EyePosition(lookingDown)},
	}
	covering, aspect := viewpoint.CoveringLens(rig, []graphics.Pose{lookingDown, lookingDown}, []graphics.FieldOfView{field, field}, 0.1, 100)
	renderer.DrawViews(world, covering, aspect, views)

	drawsIn := map[Framebuffer]int{}
	for _, draw := range fake.draws {
		drawsIn[draw.framebuffer]++
	}
	if drawsIn[100] == 0 || drawsIn[101] == 0 {
		test.Fatalf("draws per eye = %v, want the textured triangle in both", drawsIn)
	}
	if renderer.textures.uploads != 1 {
		test.Errorf("the texture was uploaded %d times for two eyes, wanted once", renderer.textures.uploads)
	}
	if renderer.uvsOn {
		test.Error("DrawViews left the UV attribute on")
	}
}
