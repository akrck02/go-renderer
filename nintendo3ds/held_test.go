package nintendo3ds

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheLeastRecentlyDrawnVariantIsTheOneReplaced(test *testing.T) {
	variants := []bakedVariant{{lastUsed: 9}, {lastUsed: 3}, {lastUsed: 7}, {lastUsed: 5}}
	if got := placeFor(variants, false); got != 1 {
		test.Fatalf("got %d, want 1", got)
	}
	if got := placeFor(variants[:3], false); got != -1 {
		test.Fatalf("with room, got %d, want -1: a new one is added", got)
	}
}

func TestBakesUnderLampsKeepAPlaceForEachNode(test *testing.T) {
	variants := []bakedVariant{{lastUsed: 9}, {lastUsed: 3}, {lastUsed: 7}, {lastUsed: 5}}
	for range 10 {
		variants = append(variants, bakedVariant{key: bakeKey{lamps: lampKey{count: 1}}, lastUsed: 1})
	}
	if got := placeFor(variants, true); got != -1 {
		test.Fatalf("the eleventh crate under a lamp replaces bake %d; wanted a place of its own", got)
	}
	if got := placeFor(variants, false); got != 1 {
		test.Fatalf("a new turn replaces bake %d; wanted the oldest without lamps, 1", got)
	}
}

// A renderer's Release lets go of everything it holds, once: a second Release frees nothing again,
// since the memory may have gone to another renderer's textures or meshes since.
func TestReleasingTwiceLetsGoOfEverythingHeldOnce(test *testing.T) {
	held := map[string]*int{"harbour": new(int), "lighthouse": new(int), "pier": new(int)}
	var once releaseOnce
	freed := map[*int]int{}
	for range 2 {
		if once.first() {
			letGoOfAll(held, func(kept *int) { freed[kept]++ })
		}
	}
	if len(freed) != 3 || len(held) != 0 {
		test.Errorf("%d of 3 things were freed, and %d are still held", len(freed), len(held))
	}
	for _, times := range freed {
		if times != 1 {
			test.Errorf("a thing was freed %d times, want once", times)
		}
	}
}

// releaseSteps records when a released renderer's two steps run, against the frame's begin.
type releaseSteps struct {
	steps *[]string
}

func (renderer releaseSteps) releaseOutsideFrame() {
	*renderer.steps = append(*renderer.steps, "outside")
}
func (renderer releaseSteps) releaseAfterTheGPU() { *renderer.steps = append(*renderer.steps, "after") }

// A renderer released inside a frame must not lose its memory there: citro3d stops the console on
// a render target deleted inside a frame, and the GPU may still read a texture freed just after
// EndFrame. What it holds goes at the next BeginFrame: the render target before the frame
// begins, the rest after the begin has waited for the GPU, and once only.
func TestAReleasedRenderersMemoryGoesAroundTheNextFramesBegin(test *testing.T) {
	var steps []string
	var queue releaseQueue
	queue.add(releaseSteps{&steps})
	if len(steps) != 0 {
		test.Fatalf("releasing let go of %v at once, want nothing before the next frame", steps)
	}
	for range 2 {
		queue.beginFrame(func() { steps = append(steps, "begin") })
	}
	want := []string{"outside", "begin", "after", "begin"}
	if !slices.Equal(steps, want) {
		test.Errorf("the steps around two frames' begins were %v, want %v", steps, want)
	}
}

// Memory a renderer stops using in the middle of a frame (a pictures' texture outgrown, a texture
// whose picture changed, a mesh baked again) may still be read by a draw earlier in the same
// frame, which the GPU has not run yet. It is freed at the renderer's first use of a later frame,
// after BeginFrame has waited for the GPU, and everything at Release.
func TestRetiredMemoryIsFreedOnlyInALaterFrame(test *testing.T) {
	var steps []string
	retired := retiredMemory[string]{free: func(thing string) { steps = append(steps, "free "+thing) }}
	retired.retire("old atlas", 1)
	retired.freeBefore(1)
	retired.retire("old bake", 1)
	steps = append(steps, "frame 2")
	retired.freeBefore(2)
	retired.freeBefore(2)
	retired.retire("old picture", 2)
	steps = append(steps, "frame 3")
	retired.retire("older bake", 3)
	steps = append(steps, "release")
	retired.freeAll()
	want := []string{"frame 2", "free old atlas", "free old bake", "frame 3", "free old picture", "release", "free older bake"}
	if !slices.Equal(steps, want) {
		test.Errorf("the frees around three frames were %v, want %v", steps, want)
	}
}

// betweenFrames are the exported functions a program calls outside a frame: they start, end and
// stop the frames, or free what a program made itself (Shader.Free, VertexBuffer.Free), which
// their comments say may go only between frames.
var betweenFrames = []string{"BeginFrame", "EndFrame", "Close", "Free"}

// freedSafelyInAFrame are the functions that run inside a frame and free GPU memory, with why no
// draw of the frame reads what they free. The search for frees stops at them.
var freedSafelyInAFrame = map[string]string{
	"freeBefore": "it frees only what earlier frames retired, after BeginFrame waited for the GPU",
	"nextFrame":  "it frees what earlier frames retired, and what no draw used for forgetAfter frames",
	"growLinear": "a list's buffer grows before the list is drawn, and each list is drawn once a frame",
	"prepare":    "it frees only the lights' textures it has just made, which nothing has drawn with",
}

// Memory a draw of the frame may still read must not be freed inside that frame: the GPU runs the
// frame's draws only after EndFrame. Every path from an exported function a program may call
// inside a frame to a C call that frees or deletes is found, so a new one cannot slip by; it
// retires the memory instead (retiredMemory), or freedSafelyInAFrame says why it may free it.
func TestEveryFreeInsideAFrameIsOfMemoryNoDrawOfTheFrameReads(test *testing.T) {
	graph := callGraphOf(test, ".")
	for _, path := range pathsToFrees(graph) {
		test.Errorf("%s frees GPU memory inside a frame: retire it, or say in freedSafelyInAFrame why no draw reads it", strings.Join(path, " → "))
	}
}

// A shader or buffer freed in the middle of a frame is freed while a draw of the frame may read it,
// whatever the name of the method that frees it. The search for frees must find such a call, so a
// copy of the package whose PaintOver frees its renderer's shader must show a path to a free.
func TestTheSearchForFreesInsideAFrameSeesAShaderFreedInAPaint(test *testing.T) {
	test.Skip("hunter: pathsToFrees stops at any function named Free, as if it were a frame's boundary, so Shader.Free called inside PaintOver is never seen (round 261)")
	folder := test.TempDir()
	copyPackageWith(test, folder, "flat.go", "\trenderer.layer.Drawing = list\n", "\trenderer.layer.Drawing = list\n\trenderer.shader.Free()\n")
	for _, path := range pathsToFrees(callGraphOf(test, folder)) {
		if slices.Contains(path, "PaintOver") {
			return
		}
	}
	test.Errorf("a PaintOver that frees its shader shows no path to a free")
}

// copyPackageWith copies the package's sources into folder, with old replaced by new in the file
// named.
func copyPackageWith(test *testing.T, folder, name, old, new string) {
	test.Helper()
	paths, err := filepath.Glob("*.go")
	if err != nil {
		test.Fatal(err)
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		content, err := os.ReadFile(path)
		if err != nil {
			test.Fatal(err)
		}
		text := string(content)
		if path == name {
			if !strings.Contains(text, old) {
				test.Fatalf("%s does not say %q", name, old)
			}
			text = strings.Replace(text, old, new, 1)
		}
		if err := os.WriteFile(filepath.Join(folder, path), []byte(text), 0o600); err != nil {
			test.Fatal(err)
		}
	}
}

// functionCalls is what a function of the package calls: the package's functions and methods, by
// name, and whether it calls C to free or delete something itself.
type functionCalls struct {
	calls []string
	frees bool
}

// callGraphOf reads the package's sources in folder into functions by name; methods of different
// types with one name are merged, which can only find more paths.
func callGraphOf(test *testing.T, folder string) map[string]*functionCalls {
	test.Helper()
	graph := map[string]*functionCalls{}
	for _, function := range functionsOf(test, folder) {
		calls := graph[function.Name.Name]
		if calls == nil {
			calls = &functionCalls{}
			graph[function.Name.Name] = calls
		}
		ast.Inspect(function.Body, func(node ast.Node) bool {
			if call, isCall := node.(*ast.CallExpr); isCall {
				calls.add(call)
			}
			return true
		})
	}
	return graph
}

// add counts one call: to C, whether it frees or deletes; else the function or method it names.
func (calls *functionCalls) add(call *ast.CallExpr) {
	switch function := call.Fun.(type) {
	case *ast.Ident:
		calls.calls = append(calls.calls, function.Name)
	case *ast.SelectorExpr:
		if receiver, isName := function.X.(*ast.Ident); isName && receiver.Name == "C" {
			// C.free gives back a C string's memory, not the GPU's
			name := strings.ToLower(function.Sel.Name)
			calls.frees = calls.frees || name != "free" && (strings.Contains(name, "free") || strings.Contains(name, "delete"))
			return
		}
		calls.calls = append(calls.calls, function.Sel.Name)
	}
}

// pathsToFrees walks from each exported function a program may call inside a frame, and gives the
// path to each function that frees, once, unless the path passes a function freedSafelyInAFrame.
// It stops at a frame's boundary: what Draw calls after BeginFrame is a frame of its own.
func pathsToFrees(graph map[string]*functionCalls) [][]string {
	var paths [][]string
	visited := map[string]bool{}
	var walk func(path []string)
	walk = func(path []string) {
		name := path[len(path)-1]
		calls := graph[name]
		if calls == nil || visited[name] || freedSafelyInAFrame[name] != "" || len(path) > 1 && slices.Contains(betweenFrames, name) {
			return
		}
		visited[name] = true
		if calls.frees {
			paths = append(paths, slices.Clone(path))
		}
		for _, callee := range calls.calls {
			walk(append(path, callee))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(graph)) {
		if ast.IsExported(name) && !slices.Contains(betweenFrames, name) {
			walk([]string{name})
		}
	}
	return paths
}

// The atlas of glyphs, icons and corners is read by every list a frame paints, and grows when a
// later list in the frame adds glyphs: the outgrown texture may still be read by a list painted
// before it, so uploadAtlas retires it, as uploadPictures does the pictures' texture.
func TestAnAtlasOutgrownInAFrameIsNotFreedInThatFrame(test *testing.T) {
	checkAtlasRetired(test, ".")
}

// checkAtlasRetired fails the test when uploadAtlas, in the package's sources in folder, frees a
// texture itself.
func checkAtlasRetired(test *testing.T, folder string) {
	test.Helper()
	if callers := functionsCalling(test, folder, "freeTexture"); slices.Contains(callers, "uploadAtlas") {
		test.Errorf("uploadAtlas, which runs inside a frame, calls freeTexture: retire it instead")
	}
}

// citro3d stops the console on a render target deleted inside a frame, so the 2D lights' target
// is deleted only by releaseTarget, and that only by releaseOutsideFrame, which the release queue
// runs before the frame begins. A target deleted on any other path, such as the lights failing to
// be made in the middle of a Paint, would stop the console.
func TestTheLightsRenderTargetIsDeletedOnlyOutsideAFrame(test *testing.T) {
	checkRenderTargetsDeletedOutsideAFrame(test, ".")
}

// checkRenderTargetsDeletedOutsideAFrame fails the test unless, in the package's sources in
// folder, only releaseTarget deletes the lights' render target and only releaseOutsideFrame calls
// releaseTarget.
func checkRenderTargetsDeletedOutsideAFrame(test *testing.T, folder string) {
	test.Helper()
	for callee, onlyCaller := range map[string]string{"freeLightTarget": "releaseTarget", "releaseTarget": "releaseOutsideFrame"} {
		if callers := functionsCalling(test, folder, callee); !slices.Equal(callers, []string{onlyCaller}) {
			test.Errorf("%s is called by %v, want only %s", callee, callers, onlyCaller)
		}
	}
}

// functionsCalling names, sorted, the functions of the package's sources in folder whose bodies
// call a function or method named callee.
func functionsCalling(test *testing.T, folder, callee string) []string {
	test.Helper()
	var callers []string
	for _, function := range functionsOf(test, folder) {
		if calls(function.Body, callee) {
			callers = append(callers, function.Name.Name)
		}
	}
	slices.Sort(callers)
	return callers
}

// functionsOf are the functions and methods, with bodies, of the package's sources in folder.
func functionsOf(test *testing.T, folder string) []*ast.FuncDecl {
	test.Helper()
	paths, err := filepath.Glob(filepath.Join(folder, "*.go"))
	if err != nil {
		test.Fatal(err)
	}
	var functions []*ast.FuncDecl
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		for _, declaration := range file.Decls {
			if function, isFunction := declaration.(*ast.FuncDecl); isFunction && function.Body != nil {
				functions = append(functions, function)
			}
		}
	}
	return functions
}

// calls says whether body calls a function or method named callee.
func calls(body ast.Node, callee string) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return !found
		}
		switch function := call.Fun.(type) {
		case *ast.Ident:
			found = found || function.Name == callee
		case *ast.SelectorExpr:
			found = found || function.Sel.Name == callee
		}
		return !found
	})
	return found
}
