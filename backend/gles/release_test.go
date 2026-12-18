package gles

import (
	"fmt"
	"maps"
	"runtime"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/scene"
)

// overlayWithEverything is a drawing that makes the overlay pass build all it can: text, a
// picture, a blurred backdrop.
func overlayWithEverything() *draw2d.List {
	list := &draw2d.List{}
	panel := draw2d.Rectangle{X: 20, Y: 20, Width: 200, Height: 100}
	list.Backdrop(panel, 12, 24)
	list.Rectangle(panel, 12, draw2d.MustHex("#ffffff20"), draw2d.Transparent, 0)
	list.Text("harbour", 30, 60, 16, draw2d.Regular, draw2d.MustHex("#ffffff"))
	return list
}

// A released renderer leaves nothing it made on the context: no program, texture, buffer or
// framebuffer, whatever its frames needed (a textured mesh, text, a blurred backdrop).
func TestAReleasedRendererLeavesNothingOnTheContext(test *testing.T) {
	counter := newGPUCounter()
	renderer := sceneRendererOn(test, counter)
	material := &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}}
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(material, []float32{0, 0, 1, 0, 0, 1})}
	world.Overlay.Drawing = overlayWithEverything()
	_, _, lens := newTexturedScene(test)
	renderer.Draw(world, lens, 640, 480)
	renderer.Release()
	flat := flatRendererOn(test, counter)
	flat.Draw(overlayWithEverything(), draw2d.MustHex("#202020"), 640, 480, 1)
	flat.Release()
	if counter.made["framebuffer"] == 0 {
		test.Fatal("no frame blurred a backdrop: the test does not reach the blur")
	}
	for _, kind := range []string{"program", "texture", "buffer", "framebuffer"} {
		if live := counter.live(kind); live != 0 {
			test.Errorf("after Release the context holds %d of %d %ss made", live, counter.made[kind], kind)
		}
	}
}

// programWatcher is a fake context that knows the program in use, and counts the programs
// deleted while they were.
type programWatcher struct {
	*recorder
	inUse        Program
	deletedInUse int
}

func (watcher *programWatcher) UseProgram(program Program) { watcher.inUse = program }
func (watcher *programWatcher) DeleteProgram(program Program) {
	if program != 0 && program == watcher.inUse {
		watcher.deletedInUse++
	}
}

// A program in use when it is deleted is only marked for deletion, and stays on the context
// while it is in use: Release switches away from the renderers' programs first, as opengl's does.
func TestReleaseDeletesNoProgramStillInUse(test *testing.T) {
	watcher := &programWatcher{recorder: newRecorder()}
	renderer := sceneRendererOn(test, watcher)
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{}, nil)}
	world.Overlay.Drawing = overlayWithEverything()
	_, _, lens := newTexturedScene(test)
	renderer.Draw(world, lens, 640, 480)
	renderer.Release()
	flat := flatRendererOn(test, watcher)
	flat.Draw(overlayWithEverything(), draw2d.MustHex("#202020"), 640, 480, 1)
	flat.Release()
	if watcher.deletedInUse != 0 {
		test.Errorf("%d programs were deleted while in use", watcher.deletedInUse)
	}
}

// A renderer made and let go of on a context that lives on (a page that swaps its scene for a
// flat view, a program that makes its renderer again with other fonts) leaves nothing on the
// context once released (Release): its programs, atlas textures, buffers and blur targets are
// deleted. Before, neither renderer had a way to let them go.
func TestARendererLetGoOfLeavesNothingOnTheContext(test *testing.T) {
	const renderers = 10
	counter := newGPUCounter()
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{}, nil)}
	_, _, lens := newTexturedScene(test)
	drawOnce := func() {
		renderer := sceneRendererOn(test, counter)
		renderer.Draw(world, lens, 640, 480)
		renderer.Release()
	}
	drawOnce()
	collect(test)
	before := liveObjects(counter)
	for range renderers {
		drawOnce()
	}
	collect(test)
	drawOnce()
	// the last renderer may still be held: at most one renderer's objects more than at first
	if after := liveObjects(counter); after > 2*before+spareObjects {
		test.Errorf("after %d renderers were let go of the context holds %d objects, %d with one", renderers, after, before)
	}
}

// namedObject is one object of a context: its kind and its name.
type namedObject struct {
	kind string
	name uint32
}

// sharedContext is a fake context shared by several renderers. It gives each new object the
// lowest name free for its kind, as native drivers do, remembers which renderer was acting when
// each object was made, and notes every delete of an object that is not the acting renderer's
// (or no longer exists).
type sharedContext struct {
	*recorder
	acting string
	owners map[namedObject]string
	wrong  []string
	// deletes counts the objects each renderer deleted
	deletes map[string]int
}

func newSharedContext() *sharedContext {
	return &sharedContext{recorder: newRecorder(), owners: map[namedObject]string{}, deletes: map[string]int{}}
}

// make gives the lowest free name of a kind to the acting renderer.
func (context *sharedContext) make(kind string) uint32 {
	name := uint32(1)
	for {
		if _, taken := context.owners[namedObject{kind, name}]; !taken {
			break
		}
		name++
	}
	context.owners[namedObject{kind, name}] = context.acting
	return name
}

// remove deletes an object, noting it when it was not the acting renderer's.
func (context *sharedContext) remove(kind string, name uint32) {
	if name == 0 { // deleting name 0 does nothing, in OpenGL ES as here
		return
	}
	object := namedObject{kind, name}
	owner, found := context.owners[object]
	if !found {
		context.wrong = append(context.wrong, fmt.Sprintf("%s deleted %s %d, which no longer exists", context.acting, kind, name))
		return
	}
	if owner != context.acting {
		context.wrong = append(context.wrong, fmt.Sprintf("%s deleted %s's %s %d", context.acting, owner, kind, name))
	}
	delete(context.owners, object)
	context.deletes[context.acting]++
}

func (context *sharedContext) CreateProgram() Program { return Program(context.make("program")) }
func (context *sharedContext) DeleteProgram(program Program) {
	context.remove("program", uint32(program))
}
func (context *sharedContext) CreateBuffer() Buffer       { return Buffer(context.make("buffer")) }
func (context *sharedContext) DeleteBuffer(buffer Buffer) { context.remove("buffer", uint32(buffer)) }
func (context *sharedContext) CreateTexture() Texture     { return Texture(context.make("texture")) }
func (context *sharedContext) DeleteTexture(texture Texture) {
	context.remove("texture", uint32(texture))
}
func (context *sharedContext) CreateFramebuffer() Framebuffer {
	return Framebuffer(context.make("framebuffer"))
}
func (context *sharedContext) DeleteFramebuffer(framebuffer Framebuffer) {
	context.remove("framebuffer", uint32(framebuffer))
}

// sharedSceneRenderer makes a scene renderer on the shared context, acting as name.
func sharedSceneRenderer(test *testing.T, context *sharedContext, name string) *SceneRenderer {
	test.Helper()
	context.acting = name
	renderer := sceneRendererOn(test, context)
	return renderer
}

// texturedWorld is a scene of one textured triangle, with text and a blurred panel over it.
func texturedWorld(picture *draw2d.Image) *scene.Scene {
	world := scene.New()
	material := &scene.Material{Texture: &scene.Texture{Picture: picture}}
	world.Nodes = []*scene.Node{triangle(material, []float32{0, 0, 1, 0, 0, 1})}
	world.Overlay.Drawing = overlayWithEverything()
	return world
}

// A renderer released twice (a deferred Release and an explicit one, two owners of one view that
// both clean up) deletes nothing a second time: by then the context may have given the same names
// to another renderer's programs, buffers and atlases, which would stop drawing. Both kinds of
// renderer are released twice here, each after another of its kind was made.
func TestARendererReleasedTwiceDeletesNoOtherRenderersObjects(test *testing.T) {
	_, _, lens := newTexturedScene(test)
	scenes := newSharedContext()
	first := sharedSceneRenderer(test, scenes, "first")
	first.Draw(texturedWorld(draw2d.NewBlankImage(16, 16)), lens, 640, 480)
	first.Release()
	second := sharedSceneRenderer(test, scenes, "second")
	second.Draw(texturedWorld(draw2d.NewBlankImage(16, 16)), lens, 640, 480)
	scenes.acting = "first"
	first.Release()
	flats := newSharedContext()
	makeFlat := func(name string) *FlatRenderer {
		flats.acting = name
		renderer := flatRendererOn(test, flats)
		renderer.Draw(overlayWithEverything(), draw2d.MustHex("#202020"), 640, 480, 1)
		return renderer
	}
	firstFlat := makeFlat("first")
	firstFlat.Release()
	makeFlat("second")
	flats.acting = "first"
	firstFlat.Release()
	for kind, context := range map[string]*sharedContext{"scene": scenes, "flat": flats} {
		if len(context.wrong) > 0 {
			test.Errorf("the %s renderer's second Release made %d wrong deletes, the first: %s", kind, len(context.wrong), context.wrong[0])
		}
	}
}

// Two renderers on one context drawing the same mesh and picture (a main view and a small map
// on one canvas) each delete only their own buffers and textures, once: when the mesh and picture
// are collected, when one renderer is released, and when the other lets go of the next ones.
func TestRenderersSharingAContextDeleteOnlyTheirOwnMeshesAndPictures(test *testing.T) {
	collectortest.Settle(test)
	context := newSharedContext()
	_, _, lens := newTexturedScene(test)
	first := sharedSceneRenderer(test, context, "first")
	second := sharedSceneRenderer(test, context, "second")
	world := texturedWorld(draw2d.NewBlankImage(16, 16))
	drawBoth := func(renderers map[string]*SceneRenderer) {
		for name, renderer := range renderers {
			context.acting = name
			renderer.Draw(world, lens, 640, 480)
		}
	}
	both := map[string]*SceneRenderer{"first": first, "second": second}
	drawBoth(both)
	world = texturedWorld(draw2d.NewBlankImage(16, 16)) // the old mesh and picture are let go of
	if !waitForDeletes(context, both, drawBoth) {
		test.Error("the renderers did not both delete the mesh and picture let go of")
	}
	context.acting = "first"
	first.Release() // still held by the program (both), as a view kept for later is
	onlySecond := map[string]*SceneRenderer{"second": second}
	drawBoth(onlySecond)
	world = texturedWorld(draw2d.NewBlankImage(16, 16))
	if !waitForDeletes(context, onlySecond, drawBoth) {
		test.Error("after the first renderer was released, the second did not delete the mesh and picture let go of")
	}
	if len(context.wrong) > 0 {
		test.Errorf("%d wrong deletes, the first: %s", len(context.wrong), context.wrong[0])
	}
	for name := range both {
		if context.deletes[name] == 0 {
			test.Errorf("%s deleted nothing: the mesh and picture were not collected", name)
		}
	}
}

// waitForDeletes draws the renderers past the planner's sweeps, then through collections until
// each has deleted something more, or collectortest.Deadline passes, and reports whether each did.
func waitForDeletes(context *sharedContext, renderers map[string]*SceneRenderer, draw func(map[string]*SceneRenderer)) bool {
	before := maps.Clone(context.deletes)
	for range plannerLetsGoAfterFrames {
		draw(renderers)
	}
	return collectortest.WaitFor(func() bool {
		for name := range renderers {
			if context.deletes[name] == before[name] {
				return false
			}
		}
		return true
	}, func() { draw(renderers) })
}

// liveTextures is how many textures the context holds.
func (context *sharedContext) liveTextures() int {
	textures := 0
	for object := range context.owners {
		if object.kind == "texture" {
			textures++
		}
	}
	return textures
}

// A picture the collector frees while frames are drawing (its cleanup runs on a goroutine of its
// own, whenever the collector gets to it) is deleted at the start of a later frame, by the
// renderer that made its texture, once.
func TestAPictureCollectedWhileFramesDrawIsDeletedOnce(test *testing.T) {
	collectortest.Settle(test)
	context := newSharedContext()
	_, _, lens := newTexturedScene(test)
	renderer := sharedSceneRenderer(test, context, "only")
	world := texturedWorld(draw2d.NewBlankImage(16, 16))
	renderer.Draw(world, lens, 640, 480)
	textures := context.liveTextures()
	world.Nodes = texturedWorld(draw2d.NewBlankImage(16, 16)).Nodes
	for range plannerLetsGoAfterFrames {
		renderer.Draw(world, lens, 640, 480)
	}
	collecting := make(chan struct{})
	go func() {
		for range collectionAttempts {
			runtime.GC()
		}
		close(collecting)
	}()
	for drawing := true; drawing; {
		renderer.Draw(world, lens, 640, 480)
		runtime.Gosched() // under WebAssembly one thread runs every goroutine: let the collecting one run
		select {
		case <-collecting:
			drawing = false
		default:
		}
	}
	collectortest.WaitFor(func() bool { return context.liveTextures() <= textures },
		func() { renderer.Draw(world, lens, 640, 480) })
	if len(context.wrong) > 0 {
		test.Errorf("%d wrong deletes, the first: %s", len(context.wrong), context.wrong[0])
	}
	if after := context.liveTextures(); after > textures {
		test.Errorf("the context holds %d textures, %d before the picture was replaced", after, textures)
	}
}

// A renderer released before it drew a frame, or released twice, lets go of what it made once and
// does not stop the program: a page that swaps its view at once, or two parts of a program that
// each let go of what they were given.
func TestARendererReleasedBeforeDrawingOrTwiceIsFine(test *testing.T) {
	fake := newRecorder()
	sceneRenderer, flat := sceneRendererOn(test, fake), flatRendererOn(test, fake)
	sceneRenderer.Release()
	sceneRenderer.Release()
	flat.Release()
	flat.Release()
	if len(fake.draws) != 0 {
		test.Errorf("releasing drew %d times", len(fake.draws))
	}
}
