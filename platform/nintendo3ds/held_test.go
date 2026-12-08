package nintendo3ds

import (
	"go/ast"
	"go/parser"
	"go/token"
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
	return functionsIn(filesOf(test, folder))
}

// filesOf are the package's sources in folder, parsed, tests left out.
func filesOf(test *testing.T, folder string) []*ast.File {
	test.Helper()
	return parsedInto(test, token.NewFileSet(), folder)
}

// parsedInto parses the package's sources in folder into files, tests left out.
func parsedInto(test *testing.T, files *token.FileSet, folder string) []*ast.File {
	test.Helper()
	paths, err := filepath.Glob(filepath.Join(folder, "*.go"))
	if err != nil {
		test.Fatal(err)
	}
	var parsed []*ast.File
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		parsed = append(parsed, file)
	}
	return parsed
}

// functionsIn are the functions and methods, with bodies, of parsed files.
func functionsIn(files []*ast.File) []*ast.FuncDecl {
	var functions []*ast.FuncDecl
	for _, file := range files {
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
