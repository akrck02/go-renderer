//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/gles"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene/sample"
)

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
	webgl := &WebGL{context: context, objects: map[uint32]js.Value{},
		matrix: js.Global().Get("Float32Array").New(16), matrix3: js.Global().Get("Float32Array").New(9)}
	webgl.matrixBytes = js.Global().Get("Uint8Array").New(webgl.matrix.Get("buffer"))
	webgl.matrix3Bytes = js.Global().Get("Uint8Array").New(webgl.matrix3.Get("buffer"))
	var functions gles.Functions = struct{ gles.Functions }{webgl}
	if arrays {
		functions = webgl
	}
	renderer, err := gles.NewSceneRenderer(functions, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world := sample.Island()
	lens := camera.Lens{Position: graphics.Vector{0, 600, 900, 1}, Target: graphics.Vector{0, 0, 0, 1}, Up: graphics.Vector{0, 1, 0, 0}, Far: 20000}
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
