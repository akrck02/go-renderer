package opengl

import (
	"slices"
	"testing"
	"weak"

	"github.com/akrck02/go-renderer/backend/gles"
	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// lightTestSide is the side of the hidden window most scene and light tests draw in, in pixels.
const lightTestSide = 64

// nightGround is a grey floor twenty units across, at night, seen from straight above.
func nightGround() (*scene.Scene, viewpoint.Lens) {
	world := scene.New()
	world.Environment.SunDirection = graphics.Vector{0, -1, 0, 0}
	world.Environment.Ambient = 0.05
	floor := &scene.Mesh{Positions: []float32{-10, 0, -10, -10, 0, 10, 10, 0, 10, 10, 0, -10},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2, 0, 2, 3},
		Material: &scene.Material{BaseColor: graphics.Vector{0.5, 0.5, 0.5, 1}}}
	world.Nodes = []*scene.Node{{Name: "floor", Mesh: floor}}
	camera := viewpoint.Lens{Position: graphics.Vector{0, 12, 0.001, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 0, -1, 0}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
	return world, camera
}

// handlesTestOwner opens a context and gives a renderer to own what the tests upload.
func handlesTestOwner(test *testing.T) contextOwner {
	test.Helper()
	openTestContext(test, lightTestSide, lightTestSide)
	renderer := newTestSceneRenderer(test)
	test.Cleanup(func() { _ = renderer }) // kept alive while its weak pointer is asked
	return weak.Make(renderer)
}

// desktopRenderer is a scene renderer that draws on a desktop, by name, as a function that draws
// a scene into the lightTestSide square frame.
type desktopRenderer struct {
	name string
	draw func(*scene.Scene, viewpoint.Lens)
}

// desktopRenderers are the two scene renderers that draw on a desktop, in a context of their own:
// opengl's, without shadows, and gles's on the desktop's functions, as it draws in a browser and
// on a phone.
func desktopRenderers(test *testing.T) []desktopRenderer {
	test.Helper()
	openTestContext(test, lightTestSide, lightTestSide)
	desktop := newTestSceneRenderer(test)
	portable, err := gles.NewSceneRenderer(newDesktopFunctions(), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	return []desktopRenderer{
		{"opengl", func(world *scene.Scene, lens viewpoint.Lens) {
			desktop.Draw(world, lens, lightTestSide, lightTestSide, 0)
		}},
		{"gles", func(world *scene.Scene, lens viewpoint.Lens) {
			portable.Draw(world, lens, lightTestSide, lightTestSide)
		}},
	}
}

// The overlay drawn over a 3D frame: a frosted panel blurs the scene under it, leaves the scene
// beside it, and what is drawn after the glass is drawn over it.
func TestAFrostedPanelOverTheSceneBlursItAndLeavesTheRest(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	const row = 64
	light, dark := pixelFromTop(60, row, texturedHeight), pixelFromTop(40, row, texturedHeight)
	outside := pixelFromTop(2, row, texturedHeight)
	list := &draw2d.List{}
	list.Backdrop(draw2d.Rectangle{X: 32, Y: 32, Width: 192, Height: 64}, 0, 6)
	list.Rectangle(draw2d.Rectangle{Width: 16, Height: 16}, 0, green, draw2d.Color{}, 0)
	world.Overlay.Drawing = list
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	frostedLight, frostedDark := pixelFromTop(60, row, texturedHeight), pixelFromTop(40, row, texturedHeight)
	if contrast, frosted := int(light[0])-int(dark[0]), int(frostedLight[0])-int(frostedDark[0]); frosted < -blurTolerance || frosted > contrast/8 {
		test.Errorf("the checker under the glass differs by %d in red, it did by %d unfrosted: not blurred", frosted, contrast)
	}
	if got := pixelFromTop(2, row, texturedHeight); got != outside {
		test.Errorf("the scene beside the glass changed from %v to %v", outside, got)
	}
	checkPixel(test, "the panel drawn after the glass", 4, 4, texturedHeight, [3]uint8{0, 255, 0}, blendingTolerance)
}

// A scene drawn into an area of the framebuffer leaves the rest of it as it was, to the overlay
// drawn over the whole.
func TestASceneDrawnInAnAreaLeavesTheRestToTheOverlay(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	gl.Viewport(0, 0, texturedWidth, texturedHeight)
	gl.ClearColor(1, 0, 1, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT)
	world.Overlay.Drawing = &draw2d.List{}
	world.Overlay.Drawing.Rectangle(draw2d.Rectangle{X: 200, Y: 100, Width: 20, Height: 20}, 0, green, draw2d.Color{}, 0)
	renderer.DrawIn(world, lens, Area{Width: texturedWidth / 2, Height: texturedHeight}, 0)
	renderer.DrawOverlay(world, texturedWidth, texturedHeight)
	magenta := [3]uint8{255, 0, 255}
	if pixel := pixelFromTop(texturedWidth/2-1, 64, texturedHeight); [3]uint8(pixel[:3]) == magenta {
		test.Error("the area's last column shows no scene")
	}
	checkPixel(test, "just past the area", texturedWidth/2, 64, texturedHeight, magenta, 0)
	checkPixel(test, "the overlay past the area", 210, 110, texturedHeight, [3]uint8{0, 255, 0}, blendingTolerance)
	checkPixel(test, "beside the overlay past the area", 180, 110, texturedHeight, magenta, 0)
}

// offscreenTarget makes a framebuffer of the test's size, with a colour texture and a depth
// buffer, as a program drawing a frame for later (a mirror, a capture) would, and binds it.
func offscreenTarget(test *testing.T, width, height int) uint32 {
	test.Helper()
	var framebuffer, color, depth uint32
	gl.GenFramebuffers(1, &framebuffer)
	gl.BindFramebuffer(gl.FRAMEBUFFER, framebuffer)
	gl.GenTextures(1, &color)
	gl.BindTexture(gl.TEXTURE_2D, color)
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, int32(width), int32(height), 0, gl.RGBA, gl.UNSIGNED_BYTE, nil)
	gl.FramebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, color, 0)
	gl.GenRenderbuffers(1, &depth)
	gl.BindRenderbuffer(gl.RENDERBUFFER, depth)
	gl.RenderbufferStorage(gl.RENDERBUFFER, gl.DEPTH_COMPONENT24, int32(width), int32(height))
	gl.FramebufferRenderbuffer(gl.FRAMEBUFFER, gl.DEPTH_ATTACHMENT, gl.RENDERBUFFER, depth)
	if status := gl.CheckFramebufferStatus(gl.FRAMEBUFFER); status != gl.FRAMEBUFFER_COMPLETE {
		test.Fatalf("the test's framebuffer is incomplete: %#x", status)
	}
	test.Cleanup(func() {
		gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
		gl.DeleteFramebuffers(1, &framebuffer)
		gl.DeleteTextures(1, &color)
		gl.DeleteRenderbuffers(1, &depth)
	})
	return framebuffer
}

// Draw promises the current framebuffer: with shadows or without, the scene and the overlay after
// it (DrawOverlay reads DRAW_FRAMEBUFFER_BINDING) land in the framebuffer the caller bound, not in
// the window, though the shadow pass binds a framebuffer of its own on the way.
func TestASceneIsDrawnIntoTheFramebufferItWasGiven(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	world.Overlay.Drawing = &draw2d.List{}
	world.Overlay.Drawing.Rectangle(draw2d.Rectangle{Width: 16, Height: 16}, 0, green, draw2d.Color{}, 0)
	magenta := [3]uint8{255, 0, 255}
	for _, shadows := range []bool{true, false} {
		renderer.Shadows.Enabled = shadows
		gl.Viewport(0, 0, texturedWidth, texturedHeight)
		gl.ClearColor(1, 0, 1, 1)
		gl.Clear(gl.COLOR_BUFFER_BIT)
		framebuffer := offscreenTarget(test, texturedWidth, texturedHeight)
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
		var bound int32
		gl.GetIntegerv(gl.DRAW_FRAMEBUFFER_BINDING, &bound)
		if uint32(bound) != framebuffer {
			test.Errorf("shadows %v: framebuffer %d is bound after the frame, wanted the caller's %d", shadows, bound, framebuffer)
		}
		if code := gl.GetError(); code != gl.NO_ERROR {
			test.Errorf("shadows %v: OpenGL error %#x after the frame", shadows, code)
		}
		gl.BindFramebuffer(gl.FRAMEBUFFER, framebuffer)
		checkPixel(test, "the overlay in the caller's framebuffer", 4, 4, texturedHeight, [3]uint8{0, 255, 0}, blendingTolerance)
		gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
		checkPixel(test, "the window, which no one drew into", texturedWidth/2, 64, texturedHeight, magenta, 0)
		checkPixel(test, "the window's corner", 4, 4, texturedHeight, magenta, 0)
	}
}

// A caller may draw into one framebuffer while another is bound for reading (the window, to read
// back from later). The scene, and the overlay's frosted glass, which binds its framebuffers for
// drawing and reading at once, leave both as the caller bound them: after the frame the caller
// reads from the framebuffer it bound for reading, not the one it drew into.
func TestAFrostedPanelBlursTheFramebufferDrawnIntoWhenAnotherIsRead(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	world.Overlay.Drawing = &draw2d.List{}
	world.Overlay.Drawing.Backdrop(draw2d.Rectangle{X: 32, Y: 32, Width: 192, Height: 64}, 0, 6)
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0) // on the window: makes the glass's targets
	gl.Viewport(0, 0, texturedWidth, texturedHeight)
	gl.ClearColor(1, 0, 1, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT) // the window, magenta: what the glass must not show
	framebuffer := offscreenTarget(test, texturedWidth, texturedHeight)
	gl.BindFramebuffer(gl.READ_FRAMEBUFFER, 0)
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	var read int32
	gl.GetIntegerv(gl.READ_FRAMEBUFFER_BINDING, &read)
	if read != 0 {
		test.Errorf("framebuffer %d is bound for reading after the frame, wanted the caller's 0", read)
	}
	checkNoMagentaUnderTheGlass(test, framebuffer, "with the window read")
}

// The glass's targets are made on the first frame that has glass (and again when the size
// changes). Making them binds framebuffers of their own (gles newTarget) before the frame is
// copied for the blur: the first frosted frame drawn offscreen still blurs the caller's
// framebuffer, never what is on the window.
func TestTheFirstFrostedFrameBlursTheFramebufferItIsDrawnInto(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	world.Overlay.Drawing = &draw2d.List{}
	world.Overlay.Drawing.Backdrop(draw2d.Rectangle{X: 32, Y: 32, Width: 192, Height: 64}, 0, 6)
	gl.Viewport(0, 0, texturedWidth, texturedHeight)
	gl.ClearColor(1, 0, 1, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT) // the window, magenta: what the glass must not show
	framebuffer := offscreenTarget(test, texturedWidth, texturedHeight)
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	checkNoMagentaUnderTheGlass(test, framebuffer, "the first frame")
}

// Once the glass's targets exist, a frame drawn offscreen blurs its own framebuffer, and leaves
// it bound for drawing and reading.
func TestALaterFrostedFrameBlursTheFramebufferItIsDrawnInto(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	renderer.Shadows.Enabled = true
	world, lens := twoTintedQuads()
	world.Overlay.Drawing = &draw2d.List{}
	world.Overlay.Drawing.Backdrop(draw2d.Rectangle{X: 32, Y: 32, Width: 192, Height: 64}, 0, 6)
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0) // on the window: makes the targets
	gl.ClearColor(1, 0, 1, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT)
	framebuffer := offscreenTarget(test, texturedWidth, texturedHeight)
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	var drawn, read int32
	gl.GetIntegerv(gl.DRAW_FRAMEBUFFER_BINDING, &drawn)
	gl.GetIntegerv(gl.READ_FRAMEBUFFER_BINDING, &read)
	if uint32(drawn) != framebuffer || uint32(read) != framebuffer {
		test.Errorf("after the frame %d is drawn into and %d read; want the caller's %d for both", drawn, read, framebuffer)
	}
	checkNoMagentaUnderTheGlass(test, framebuffer, "a later frame")
	if code := gl.GetError(); code != gl.NO_ERROR {
		test.Errorf("OpenGL error %#x after the frame", code)
	}
}

// checkNoMagentaUnderTheGlass reads the middle of the glass in a framebuffer: the window's
// magenta there means the blur copied the window.
func checkNoMagentaUnderTheGlass(test *testing.T, framebuffer uint32, frame string) {
	test.Helper()
	gl.BindFramebuffer(gl.READ_FRAMEBUFFER, framebuffer)
	if under := pixelFromTop(texturedWidth/2, 64, texturedHeight); under[0] > 200 && under[2] > 200 && under[1] < 100 {
		test.Errorf("%s: the glass shows %v, the window's magenta", frame, under)
	}
}

// scene.Scene is a struct a program fills itself, and Go's way is that a literal works: a zero
// Environment means the default light (Environment.Effective), so a Scene literal, not made
// by scene.New, shows its lit ground (not a floor and a sky all black, with nothing to say why),
// and is drawn as scene.New's scene is, its ambient as well as its sun, by both renderers.
func TestALiteralSceneIsDrawnAsNewsScene(test *testing.T) {
	for _, renderer := range desktopRenderers(test) {
		made, lens := nightGround()
		made.Environment = scene.DefaultEnvironment()
		renderer.draw(made, lens)
		byNew := middlePixel()
		if byNew[0] == 0 && byNew[1] == 0 && byNew[2] == 0 {
			test.Errorf("%s: a lit floor in New's scene shows %v", renderer.name, byNew)
		}
		renderer.draw(&scene.Scene{Nodes: made.Nodes}, lens)
		if literal := middlePixel(); literal != byNew {
			test.Errorf("%s: the floor shows %v in a literal scene and %v in New's", renderer.name, literal, byNew)
		}
	}
}

// gles lights a zero environment wholly as the default light, its ambient as well as its sun: a
// scene left zero draws as one given that light outright.
func TestGlesDrawsAZeroEnvironmentAsTheDefaultLight(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	portable, err := gles.NewSceneRenderer(newDesktopFunctions(), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	made, lens := nightGround()
	zero := &scene.Scene{Nodes: made.Nodes}
	portable.Draw(zero, lens, lightTestSide, lightTestSide)
	unset := middlePixel()
	given := &scene.Scene{Nodes: made.Nodes, Environment: zero.Environment.Effective()}
	portable.Draw(given, lens, lightTestSide, lightTestSide)
	if shown := middlePixel(); shown != unset {
		test.Errorf("a zero environment shows %v, the default light given outright %v", unset, shown)
	}
}

// A frame takes every change mark of what it draws (scene's contract, scene.UntakenMarks): a
// mark left would make every later frame upload the mesh, or prepare the instances, again.
func TestAFrameTakesEveryMarkOfWhatItDraws(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer := newTestSceneRenderer(test)
	renderer.Shadows.Enabled = true // the shadow pass draws the meshes too, and must leave no mark
	world, lens := nightGround()
	post := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2}}
	posts := &scene.Instances{}
	for index := range 3 {
		posts.Transforms = append(posts.Transforms, graphics.Translate(graphics.Vector{float32(index*2 - 2), 0, 0, 0}))
	}
	world.Nodes = append(world.Nodes, &scene.Node{Name: "posts", Mesh: post, Instances: posts})
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	world.Nodes[0].Mesh.Dirty = true
	posts.MarkChanged(1)
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	if untaken := world.UntakenMarks(); len(untaken) != 0 {
		test.Errorf("after a frame that drew them: %q", untaken)
	}
}

// BenchmarkDrawingTheSampleIsland measures a frame of the sample island, its textures included, the
// GPU's work waited for.
func BenchmarkDrawingTheSampleIsland(benchmark *testing.B) {
	measureSceneFrame(benchmark, sample.Island())
}

// BenchmarkDrawingTheSampleIslandWithoutTextures measures the same frame with every surface in its
// plain colour: what a scene without textures costs.
func BenchmarkDrawingTheSampleIslandWithoutTextures(benchmark *testing.B) {
	world := sample.Island()
	world.Walk(func(node *scene.Node, _ graphics.Matrix) {
		if node.Mesh != nil && node.Mesh.Material != nil {
			node.Mesh.Material.Texture = nil
		}
	})
	measureSceneFrame(benchmark, world)
}

// BenchmarkDrawingTheSampleIslandWithoutWater measures the same frame with no sea, river or
// waterfall: what water costs, the difference with BenchmarkDrawingTheSampleIsland.
func BenchmarkDrawingTheSampleIslandWithoutWater(benchmark *testing.B) {
	measureSceneFrame(benchmark, islandWithoutWater())
}

// islandWithoutWater is the sample island without its sea, river and waterfall: the nodes that
// follow the camera (the sea's) and those whose material carries a shading (all of them water).
func islandWithoutWater() *scene.Scene {
	world := sample.Island()
	world.Nodes = slices.DeleteFunc(world.Nodes, func(node *scene.Node) bool {
		return node.FollowsCamera || node.Mesh != nil && node.Mesh.Material != nil && node.Mesh.Material.Shading != nil
	})
	return world
}

// measureSceneFrame measures a frame of a scene seen by islandCamera, drawn again and again.
func measureSceneFrame(benchmark *testing.B, world *scene.Scene) {
	openTestContext(benchmark, measuredWidth, measuredHeight)
	renderer := newTestSceneRenderer(benchmark)
	renderer.Shadows.Enabled = true // a whole frame, as a program draws it
	lens := islandCamera()
	renderer.Draw(world, lens, measuredWidth, measuredHeight, 1)
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for range benchmark.N {
		renderer.Draw(world, lens, measuredWidth, measuredHeight, 1)
		gl.Finish()
	}
}

// islandCamera looks at the sample island's village from the shore.
func islandCamera() viewpoint.Lens {
	return viewpoint.Lens{Position: graphics.Vector{60, 30, 80, 1}, Target: graphics.Vector{20, 8, 15, 1},
		Up: graphics.Vector{0, 1, 0, 0}, FieldOfViewRadians: 1, Near: 0.5, Far: 2000}
}

// A window shrunk to nothing (minimised) has no frame: the renderer neither plans nor draws a size
// of zero or less, so the scene's change marks wait for the next real frame, which takes them.
func TestAFrameOfNoSizeIsNeitherPlannedNorDrawn(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer := newTestSceneRenderer(test)
	world, lens := nightGround()
	world.Nodes[0].Mesh.Dirty = true
	for _, size := range [][2]int{{0, 0}, {0, lightTestSide}, {lightTestSide, -1}} {
		renderer.Draw(world, lens, size[0], size[1], 0)
		renderer.DrawIn(world, lens, Area{Width: size[0], Height: size[1]}, 0)
	}
	if untaken := world.UntakenMarks(); len(untaken) == 0 {
		test.Fatal("a frame of no size was planned: it took the scene's marks")
	}
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	if untaken := world.UntakenMarks(); len(untaken) != 0 {
		test.Errorf("the first real frame left %q", untaken)
	}
}
