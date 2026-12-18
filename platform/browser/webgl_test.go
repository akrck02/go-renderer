//go:build js && wasm

package browser

import (
	"errors"
	"fmt"
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/backend/gles"
	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint"
)

// A browser gives a lost context back only to a page that asked for it, by cancelling the
// webglcontextlost event; then it sends webglcontextrestored, after which every buffer, texture,
// program and vertex array object made before is gone and must be made again.
func TestALostWebGLContextIsAskedBack(test *testing.T) {
	webglOnFakePage(test)
	lost := js.Global().Call("eval", `({defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }})`)
	sendToPage("webglcontextlost", lost)
	if !lost.Get("defaultPrevented").Bool() {
		test.Error("a lost context was not asked back: the browser will not restore it")
	}
}

// The program made its renderers itself, so only it can make them again: the page draws again
// once it has.
func TestARestoredWebGLContextRemakesTheRenderers(test *testing.T) {
	webgl := webglOnFakePage(test)
	webgl.CreateBuffer()
	remade := 0
	webgl.OnRestored(func() { remade++ })
	sendToPage("webglcontextrestored", js.Global().Get("Object").New())
	if remade != 1 {
		test.Errorf("the renderers were remade %d times after the context came back, want 1", remade)
	}
	if len(webgl.objects) != 0 {
		test.Errorf("%d objects of the lost context are still kept", len(webgl.objects))
	}
}

// A program that says nothing still comes back drawing: its page starts over.
func TestARestoredWebGLContextWithNothingToRemakeReloadsThePage(test *testing.T) {
	webglOnFakePage(test)
	sendToPage("webglcontextrestored", js.Global().Get("Object").New())
	if reloads := js.Global().Get("location").Get("reloads").Int(); reloads != 1 {
		test.Errorf("the page was reloaded %d times after the context came back, want 1", reloads)
	}
}

// webglOnFakePage opens WebGL on a fake page's canvas, over a context that draws nothing.
func webglOnFakePage(test *testing.T) *WebGL {
	test.Helper()
	element := fakePage(test)
	element.Set("getContext", js.Global().Call("eval", "() => "+countingContext))
	canvas := &Canvas{element: element, changed: func() {}}
	canvas.attach(input.NewState())
	test.Cleanup(canvas.Detach)
	webgl, err := canvas.WebGL(true)
	if err != nil {
		test.Fatal(err)
	}
	return webgl
}

// losableContext is a WebGL2 context that draws nothing and can be lost: set lost (or name the
// call that loses it in loseAt) and from then on it makes nothing (create* give null), answers
// nothing, and throws a TypeError for a null shader or program where WebGL's interface requires
// one, as browsers do lost or not.
const losableContext = `(() => {
	const needsObject = new Set(["shaderSource", "compileShader", "getShaderParameter",
		"getShaderInfoLog", "attachShader", "detachShader", "linkProgram", "getProgramParameter",
		"getProgramInfoLog", "getUniformLocation", "getAttribLocation", "bindAttribLocation",
		"validateProgram", "getUniformBlockIndex", "uniformBlockBinding", "getActiveUniform"]);
	const answers = {getShaderParameter: true, getProgramParameter: true, getParameter: 4096};
	const state = {lost: false, loseAt: "", isContextLost() { return state.lost; }};
	return new Proxy(state, {get(target, name) {
		if (name in target) return target[name];
		return target[name] = function(...values) {
			if (name === state.loseAt) state.lost = true;
			const checked = name === "attachShader" || name === "detachShader" ? values.slice(0, 2) : values.slice(0, 1);
			if (needsObject.has(name) && checked.some((value) => value === null)) {
				throw new TypeError("Failed to execute '" + name + "': parameter is not of type 'WebGLShader' or 'WebGLProgram'");
			}
			if (state.lost) return null;
			const makes = name.startsWith("create") || name === "getUniformLocation";
			return makes ? {} : (name in answers ? answers[name] : null);
		};
	}});
})()`

// webglOver makes the binding over a context of the page's own.
func webglOver(context js.Value) *WebGL {
	webgl := &WebGL{context: context, objects: map[uint32]js.Value{},
		matrix: js.Global().Get("Float32Array").New(16), matrix3: js.Global().Get("Float32Array").New(9)}
	webgl.matrixBytes = js.Global().Get("Uint8Array").New(webgl.matrix.Get("buffer"))
	webgl.matrix3Bytes = js.Global().Get("Uint8Array").New(webgl.matrix3.Get("buffer"))
	return webgl
}

// caught runs work and returns what it panicked with, or nil.
func caught(work func()) (panicked any) {
	defer func() { panicked = recover() }()
	work()
	return nil
}

// A context lost while a renderer is being made, after its shaders compiled and before its
// program is linked (a GPU reset that comes then), makes NewSceneRenderer and NewFlatRenderer
// fail with an error, as a context lost before they began does (0d3ab43), not panic.
func TestAContextLostWhileARendererIsMadeFailsWithAnError(test *testing.T) {
	for _, loseAt := range []string{"createProgram", "linkProgram"} {
		for name, make := range map[string]func(gles.Functions) error{
			"scene": func(functions gles.Functions) error {
				_, err := gles.NewSceneRenderer(functions, overlay.Fonts{})
				return err
			},
			"flat": func(functions gles.Functions) error {
				_, err := gles.NewFlatRenderer(functions, overlay.Fonts{})
				return err
			},
		} {
			context := js.Global().Call("eval", losableContext)
			context.Set("loseAt", loseAt)
			var err error
			if panicked := caught(func() { err = make(webglOver(context)) }); panicked != nil {
				test.Errorf("lost at %s, the %s renderer panicked: %v", loseAt, name, fmt.Sprint(panicked))
				continue
			}
			if !errors.Is(err, gles.ProgramNotLinked) {
				test.Errorf("lost at %s, the %s renderer gave %v, want gles.program-not-linked", loseAt, name, err)
			}
		}
	}
}

// Between losing its context and getting it back, the page goes on drawing with the renderer it
// has: frames that upload what they have not drawn before (a new mesh, a picture, text, a blurred
// panel, whose objects the lost context gives as null) draw nothing and do not panic.
func TestFramesDrawnWhileTheContextIsLostDoNotPanic(test *testing.T) {
	context := js.Global().Call("eval", losableContext)
	renderer, err := gles.NewSceneRenderer(webglOver(context), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world := sample.Island()
	lens := viewpoint.Lens{Position: graphics.Vector{0, 600, 900, 1}, Target: graphics.Vector{0, 0, 0, 1}, Up: graphics.Vector{0, 1, 0, 0}, Far: 20000}
	renderer.Draw(world, lens, 640, 480)
	context.Set("lost", true)
	list := &draw2d.List{}
	panel := draw2d.Rectangle{X: 20, Y: 20, Width: 200, Height: 100}
	list.Backdrop(panel, 12, 24)
	list.Rectangle(panel, 12, draw2d.MustHex("#ffffff20"), draw2d.Transparent, 0)
	list.Text("a harbour after the storm", 30, 60, 23, draw2d.Regular, draw2d.MustHex("#ffffff"))
	world.Overlay.Drawing = list
	picture := &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(8, 8)}}
	world.Nodes = append(world.Nodes, &scene.Node{Transform: graphics.Identity(), Mesh: &scene.Mesh{
		Positions: []float32{0, 0, 0, 100, 0, 0, 0, 0, 100}, Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0},
		Colors: []float32{1, 1, 1, 1, 1, 1, 1, 1, 1}, Material: picture}})
	for frame := range 3 {
		if panicked := caught(func() { renderer.Draw(world, lens, 640, 480) }); panicked != nil {
			test.Fatalf("frame %d over the lost context panicked: %v", frame, panicked)
		}
	}
}

// rendererOverLostContext makes a renderer over a lost context, and returns the error it gave or
// what it panicked with.
func rendererOverLostContext(make func(gles.Functions) error) (err error, panicked any) {
	context := js.Global().Call("eval", losableContext)
	context.Set("lost", true)
	defer func() { panicked = recover() }()
	return make(webglOver(context)), nil
}

// A context lost again while the program remakes its renderers in OnRestored (a GPU that resets
// twice, a phone that puts the tab aside again), or already lost when the page opens, makes
// NewSceneRenderer and NewFlatRenderer return an error the program can log and wait past, as
// web-island's and web-emoji's OnRestored do, not panic out of the page's event handler.
func TestARendererMadeOverALostContextFailsWithAnError(test *testing.T) {
	for name, make := range map[string]func(gles.Functions) error{
		"scene": func(functions gles.Functions) error {
			_, err := gles.NewSceneRenderer(functions, overlay.Fonts{})
			return err
		},
		"flat": func(functions gles.Functions) error {
			_, err := gles.NewFlatRenderer(functions, overlay.Fonts{})
			return err
		},
	} {
		err, panicked := rendererOverLostContext(make)
		if panicked != nil {
			test.Errorf("the %s renderer panicked over a lost context: %v", name, fmt.Sprint(panicked))
			continue
		}
		if !errors.Is(err, gles.ShaderNotCompiled) {
			test.Errorf("the %s renderer made over a lost context gave %v, want gles.shader-not-compiled", name, err)
		}
	}
}

// A context lost and given back twice (a GPU that resets again) is asked back each time and
// remakes the renderers each time, with nothing of either lost context kept.
func TestAContextLostTwiceIsAskedBackAndRemadeTwice(test *testing.T) {
	webgl := webglOnFakePage(test)
	remade := 0
	webgl.OnRestored(func() {
		remade++
		webgl.CreateBuffer() // the remade renderer's own
	})
	webgl.CreateBuffer()
	for loss := range 2 {
		lost := js.Global().Call("eval", `({defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }})`)
		sendToPage("webglcontextlost", lost)
		if !lost.Get("defaultPrevented").Bool() {
			test.Errorf("loss %d was not asked back", loss+1)
		}
		sendToPage("webglcontextrestored", js.Global().Get("Object").New())
		if remade != loss+1 {
			test.Errorf("after restore %d the renderers were remade %d times", loss+1, remade)
		}
		if kept := len(webgl.objects); kept != 1 {
			test.Errorf("after restore %d the context keeps %d objects, want the remade renderer's one", loss+1, kept)
		}
	}
}

// The browser answers the context's own largest texture side, and 32-bit indices, half-float
// textures and pictures of any sides, which every WebGL2 context reads.
func TestWebGLSaysWhatItsContextTakes(test *testing.T) {
	context := js.Global().Call("eval", `({getParameter: (name) => name === 0x0D33 ? 4096 : null})`)
	limits := (&WebGL{context: context}).Limits()
	if want := (gles.Limits{LargestTextureSide: 4096, ReadsLargeIndices: true, ReadsHalfFloatTextures: true, SamplesAnySides: true}); limits != want {
		test.Errorf("WebGL says %+v, want %+v", limits, want)
	}
}

// countingContext is a WebGL2 context that draws nothing and counts the calls made to it: each
// method a plain JavaScript function, so a call costs what crossing from Go into the page does.
const countingContext = `(() => {
	const counted = {calls: 0};
	const answers = {getShaderParameter: true, getProgramParameter: true, getParameter: 4096};
	return new Proxy(counted, {get(target, name) {
		if (name in target) return target[name];
		const answer = name in answers ? answers[name] : null;
		const makes = name.startsWith("create") || name === "getUniformLocation";
		return target[name] = function() { counted.calls++; return makes ? {} : answer; };
	}});
})()`

// islandOverWebGL makes a scene renderer of the sample island over a counting context, with the
// context's vertex array objects or, through a Functions that hides them, without.
func islandOverWebGL(test testing.TB, arrays bool) (draw func(), calls func() int) {
	context := js.Global().Call("eval", countingContext)
	webgl := webglOver(context)
	var functions gles.Functions = struct{ gles.Functions }{webgl}
	if arrays {
		functions = webgl
	}
	renderer, err := gles.NewSceneRenderer(functions, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world := sample.Island()
	lens := viewpoint.Lens{Position: graphics.Vector{0, 600, 900, 1}, Target: graphics.Vector{0, 0, 0, 1}, Up: graphics.Vector{0, 1, 0, 0}, Far: 20000}
	draw = func() { renderer.Draw(world, lens, 1280, 800) }
	draw() // the first frame uploads
	return draw, func() int { return context.Get("calls").Int() }
}

// With WebGL2's vertex array objects, an unchanged frame of the island makes fewer calls into the
// page than describing every draw's vertices does.
func TestAnIslandFrameMakesFewerCallsWithVertexArrayObjects(test *testing.T) {
	counts := [2]int{}
	for index, arrays := range []bool{false, true} {
		draw, calls := islandOverWebGL(test, arrays)
		before := calls()
		draw()
		counts[index] = calls() - before
	}
	if counts[1] >= counts[0] {
		test.Errorf("an island frame makes %d calls with vertex array objects, %d without", counts[1], counts[0])
	}
	test.Logf("calls in an unchanged island frame: %d without vertex array objects, %d with", counts[0], counts[1])
}

func benchmarkIslandOverWebGL(benchmark *testing.B, arrays bool) {
	draw, calls := islandOverWebGL(benchmark, arrays)
	before := calls()
	benchmark.ResetTimer()
	for range benchmark.N {
		draw()
	}
	benchmark.ReportMetric(float64(calls()-before)/float64(benchmark.N), "calls/frame")
}

// BenchmarkAnIslandFrameOverWebGL is a frame of the sample island over a context that draws
// nothing: what the renderer and the crossings into the page cost, without the GPU.
func BenchmarkAnIslandFrameOverWebGL(benchmark *testing.B) {
	benchmark.Run("describing every draw", func(benchmark *testing.B) { benchmarkIslandOverWebGL(benchmark, false) })
	benchmark.Run("vertex array objects", func(benchmark *testing.B) { benchmarkIslandOverWebGL(benchmark, true) })
}

// An unchanged frame of the island, the renderer and every crossing into the page together,
// allocates nothing: a page draws one sixty times a second, and the garbage collector's pauses
// would show as dropped frames.
func TestAnUnchangedIslandFrameAllocatesNothing(test *testing.T) {
	draw, _ := islandOverWebGL(test, true)
	if allocations := testing.AllocsPerRun(20, draw); allocations != 0 {
		test.Errorf("an island frame allocated %v times", allocations)
	}
}

// SetBufferData hands WebGL2 the scratch array with where the bytes start and how many there
// are, so a smaller upload after a larger one sends its own bytes, not the larger one's tail.
func TestBufferDataSendsItsBytesWithTheirLength(test *testing.T) {
	context := js.Global().Call("eval", `({bufferData(target, data, usage, offset, length) {
		this.sent = Array.from(length === undefined ? data : data.subarray(offset, offset + length));
	}})`)
	webgl := webglOver(context)
	for _, data := range [][]byte{{1, 2, 3, 4, 5, 6}, {7, 8}, {}} {
		webgl.SetBufferData(gles.ArrayBuffer, data, gles.StaticDraw)
		if sent := context.Get("sent"); sent.Length() != len(data) || len(data) > 0 && sent.Index(len(data)-1).Int() != int(data[len(data)-1]) {
			test.Errorf("uploading %v sent %v", data, sent)
		}
	}
}
