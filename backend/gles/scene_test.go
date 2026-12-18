package gles

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint"
)

func islandCamera() viewpoint.Lens {
	return viewpoint.Lens{Position: graphics.Vector{0, 600, 900, 1}, Target: graphics.Vector{0, 0, 0, 1}, Up: graphics.Vector{0, 1, 0, 0}, Far: 20000}
}

func TestTheSceneRendererDrawsTheSampleIsland(test *testing.T) {
	fake := newRecorder()
	renderer := sceneRendererOn(test, fake)
	world := sample.Island()
	renderer.Draw(world, islandCamera(), 1280, 800)
	// the ground, the water and the other meshes, and the forest in a few batches
	if len(fake.draws) < 5 || len(fake.draws) > 60 {
		test.Fatalf("draw calls = %d, want the meshes and a call per batch of trees", len(fake.draws))
	}
	if fake.bufferUploads[ElementArrayBuffer] == 0 {
		test.Fatal("no index buffer was uploaded")
	}
}

func TestASecondFrameSendsOnlyWhatChanged(test *testing.T) {
	fake := newRecorder()
	renderer := sceneRendererOn(test, fake)
	world := sample.Island()
	renderer.Draw(world, islandCamera(), 1280, 800)
	firstValues := fake.uniformValues
	fake.forget()
	renderer.Draw(world, islandCamera(), 1280, 800)
	// every call is a trip through the bindings: x/mobile's crosses threads every three calls. What
	// is left changes from one draw to the next (a material's colour and kind)
	if fake.uniformValues >= firstValues {
		test.Fatalf("uniform values sent: %d on the first frame, %d on the same frame again; want fewer", firstValues, fake.uniformValues)
	}
	// the three both programs read stay on; the quads' own two (pictures and backdrop) go on for
	// the overlay and off after, and the UVs once, for the textured draws, which come together
	if fake.enables > 3 {
		test.Fatalf("vertex attributes switched on %d times again; want only the quads' own two and the UVs", fake.enables)
	}
}

// markedFloor is a floor with a row of instanced posts on it, every part in the camera's view,
// with each change mark a program sets after an edit: a mesh Dirty, instances Changed.
func markedFloor() (*scene.Scene, viewpoint.Lens) {
	floor := &scene.Mesh{Positions: []float32{-10, 0, -10, -10, 0, 10, 10, 0, 10, 10, 0, -10},
		Indices: []uint32{0, 1, 2, 0, 2, 3}, Material: &scene.Material{BaseColor: graphics.Vector{0.5, 0.5, 0.5, 1}}}
	post := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2}}
	posts := &scene.Instances{}
	for index := range 3 {
		posts.Transforms = append(posts.Transforms, graphics.Translate(graphics.Vector{float32(index*2 - 2), 0, 0, 0}))
	}
	world := scene.New()
	world.Nodes = []*scene.Node{{Name: "floor", Mesh: floor}, {Name: "posts", Mesh: post, Instances: posts}}
	lens := viewpoint.Lens{Position: graphics.Vector{0, 12, 0.001, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 0, -1, 0}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
	return world, lens
}

// A frame takes every change mark of what it draws (scene's contract, scene.UntakenMarks): a
// mark left would make every later frame upload the mesh, or prepare the instances, again.
func TestAFrameTakesEveryMarkOfWhatItDraws(test *testing.T) {
	renderer := sceneRendererOn(test, newRecorder())
	world, lens := markedFloor()
	renderer.Draw(world, lens, 640, 480)
	world.Nodes[0].Mesh.Dirty = true
	world.Nodes[1].Instances.MarkChanged(1)
	renderer.Draw(world, lens, 640, 480)
	if untaken := world.UntakenMarks(); len(untaken) != 0 {
		test.Errorf("after a frame that drew them: %q", untaken)
	}
}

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
	renderer := sceneRendererOn(test, fake)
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
	renderer := sceneRendererOn(test, fake)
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
		renderer := sceneRendererOn(test, fake)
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
	renderer := sceneRendererOn(test, fake)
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
	renderer := sceneRendererOn(test, fake)
	renderer.DrawViews(sample.Island(), viewpoint.Lens{}, 1, nil)
	if renderer.plans != 0 || len(fake.draws) != 0 {
		test.Fatalf("planned %d frames and drew %d calls for no views", renderer.plans, len(fake.draws))
	}
}

func TestASeeThroughSceneClearsToNothingSoTheRoomShows(test *testing.T) {
	for _, seeThrough := range []bool{false, true} {
		fake := newRecorder()
		renderer := sceneRendererOn(test, fake)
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

// quietRecorder is a recorder that keeps nothing per call, so counting allocations counts the
// renderer's only.
type quietRecorder struct{ *recorder }

func (quietRecorder) DrawArrays(Enum, int, int) {}

func (quietRecorder) DrawElements(Enum, int, Enum, int) {}

func (quietRecorder) SetViewport(int, int, int, int) {}

func (quietRecorder) SetClearColor(float32, float32, float32, float32) {}

func (quietRecorder) Clear(Enum) {}

// framesCounted are the frames drawn in the one run AllocsPerRun counts. It divides what it
// counts by its runs, rounding down, so ten runs of one frame would hide an allocation made
// every few frames; one run of ten frames shows each.
const framesCounted = 10

// unchangedFrameAllocations draws a world twice, then counts what the next unchanged frames
// allocate, all of them together.
func unchangedFrameAllocations(test *testing.T, world *scene.Scene, lens viewpoint.Lens) float64 {
	test.Helper()
	renderer := sceneRendererOn(test, quietRecorder{newRecorder()})
	renderer.Draw(world, lens, 640, 480)
	renderer.Draw(world, lens, 640, 480)
	return testing.AllocsPerRun(1, func() {
		for range framesCounted {
			renderer.Draw(world, lens, 640, 480)
		}
	})
}

// The plan promises no cost per frame: a second frame of a scene that did not change allocates
// nothing. Checked today, before the fitting is added, so the fitting cannot add any unseen.
func TestASecondUnchangedSceneFrameAllocatesNothing(test *testing.T) {
	world, lens := aForest()
	world.Nodes[0].Mesh.Material = &scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}}
	world.Nodes = append(world.Nodes, triangle(&scene.Material{}, nil))
	if allocations := unchangedFrameAllocations(test, world, lens); allocations != 0 {
		test.Errorf("an unchanged frame allocated %v times", allocations)
	}
}

// A mesh without a material (a glTF file may have none) is drawn with a default one, which the
// planner made anew for every such mesh in every frame: an allocation per mesh per frame, against
// the plan's "per frame: nothing". It now keeps one.
func TestAnUnchangedFrameWithAMeshWithoutMaterialAllocatesNothing(test *testing.T) {
	world, lens := aForest()
	if allocations := unchangedFrameAllocations(test, world, lens); allocations != 0 {
		test.Errorf("an unchanged frame with a mesh without material allocated %v times", allocations)
	}
}

// The overlay's side of the same promise: a second unchanged frame of glass, a light and cards
// allocates nothing.
func TestASecondUnchangedOverlayFrameAllocatesNothing(test *testing.T) {
	renderer := flatRendererOn(test, quietRecorder{newRecorder()})
	list, background := litPanelFrame(), draw2d.MustHex("#202020")
	renderer.Draw(list, background, 800, 600, 1)
	renderer.Draw(list, background, 800, 600, 1)
	allocations := testing.AllocsPerRun(1, func() {
		for range framesCounted {
			renderer.Draw(list, background, 800, 600, 1)
		}
	})
	if allocations != 0 {
		test.Errorf("%d unchanged overlay frames allocated %v times", framesCounted, allocations)
	}
}

// framesBeforeCounting are drawn before allocations are counted: past the planner's first sweeps,
// so what it settles once is not counted as a frame's cost.
const framesBeforeCounting = 200

// changedFramesCounted are the changing frames counted in one run, a few hundred so an
// allocation made once every hundred frames shows.
const changedFramesCounted = 300

// frameChange is one way a living scene changes between frames, made on its world and camera.
type frameChange struct {
	name   string
	world  *scene.Scene
	change func(world *scene.Scene, lens *viewpoint.Lens, step int)
}

// commonFrameChanges are the camera turning, a node moving, the header's clock and one instance
// of a forest moving.
func commonFrameChanges() []frameChange {
	clock := make([]string, 60)
	for minute := range clock {
		clock[minute] = fmt.Sprintf("12:%02d", minute)
	}
	return []frameChange{
		{"the camera turning round the island", sample.Island(), func(_ *scene.Scene, lens *viewpoint.Lens, step int) {
			angle := float64(step%360) * math.Pi / 180
			lens.Position = graphics.Vector{float32(900 * math.Sin(angle)), 600, float32(900 * math.Cos(angle)), 1}
		}},
		{"a node moving", sample.Island(), func(world *scene.Scene, _ *viewpoint.Lens, step int) {
			world.Nodes[len(world.Nodes)-1].Transform = graphics.Translate(graphics.Vector{float32(step % 50), 0, 0, 0})
		}},
		{"the header's clock", sample.Island(), func(world *scene.Scene, _ *viewpoint.Lens, step int) {
			world.Overlay.Header = append(world.Overlay.Header[:0], scene.HeaderLine{Icon: "clock", Text: clock[step%60]})
		}},
		{"one instance of a forest moving", forestOnly(), func(world *scene.Scene, _ *viewpoint.Lens, step int) {
			instances := world.Nodes[0].Instances
			instances.Transforms[0] = graphics.Translate(graphics.Vector{float32(step % 7), 0, 0, 0})
			if step == 0 {
				markEveryInstance(instances)
				return
			}
			instances.MarkChanged(0)
		}},
	}
}

// What changes from one frame to the next in a living scene costs no allocation: a phone that
// draws sixty frames a second would otherwise feed the collector sixty times a second.
func TestCommonChangesBetweenFramesAllocateNothing(test *testing.T) {
	for _, each := range commonFrameChanges() {
		renderer := sceneRendererOn(test, quietRecorder{newRecorder()})
		lens, step := islandCamera(), 0
		frame := func() {
			each.change(each.world, &lens, step)
			step++
			renderer.Draw(each.world, lens, 640, 480)
		}
		for range framesBeforeCounting {
			frame()
		}
		allocations := testing.AllocsPerRun(1, func() {
			for range changedFramesCounted {
				frame()
			}
		})
		if allocations != 0 {
			test.Errorf("%s allocated %v times in %d frames", each.name, allocations, changedFramesCounted)
		}
	}
}

// forestOnly is aForest's world, its instanced node first, seen from the island's camera.
func forestOnly() *scene.Scene {
	world, _ := aForest()
	slices.SortStableFunc(world.Nodes, func(first, second *scene.Node) int {
		return cmp.Compare(boolToInteger(second.Instances != nil), boolToInteger(first.Instances != nil))
	})
	return world
}

// markEveryInstance marks all of a set of instances changed at once, as a program that places a
// whole forest does. The set's record of changes grows once to its full size, which it would
// otherwise reach only after as many frames as there are instances, allocating on the way (a
// cost that scene's TakeChanges accepts once), so the frames counted after it are steady.
func markEveryInstance(instances *scene.Instances) {
	for index := range instances.Transforms {
		instances.MarkChanged(index)
	}
}

// A window shrunk to nothing (minimised, or a pane dragged shut) has no frame to draw: the renderer
// plans and draws nothing for a size of zero or less, and the next real frame draws as ever.
func TestAFrameOfNoSizeIsNeitherPlannedNorDrawn(test *testing.T) {
	fake := newRecorder()
	renderer := sceneRendererOn(test, fake)
	world := sample.Island()
	for _, size := range [][2]int{{0, 0}, {0, 800}, {1280, 0}, {-1, 800}, {1280, -1}} {
		renderer.Draw(world, islandCamera(), size[0], size[1])
		if len(fake.draws) != 0 || len(fake.viewports) != 0 || len(fake.clears) != 0 {
			test.Fatalf("a %d × %d frame made %d draws, %d viewports and %d clears, want none", size[0], size[1], len(fake.draws), len(fake.viewports), len(fake.clears))
		}
	}
	renderer.Draw(world, islandCamera(), 1280, 800)
	if len(fake.draws) == 0 {
		test.Error("the first real frame after them drew nothing")
	}
}
