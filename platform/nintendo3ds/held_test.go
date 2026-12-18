package nintendo3ds

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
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

// A renderer's Release lets go of everything it holds, each thing once, and keeps nothing: the
// memory may go to another renderer's textures or meshes since.
func TestLettingGoOfAllFreesEachThingOnceAndKeepsNone(test *testing.T) {
	held := map[string]*int{"harbour": new(int), "lighthouse": new(int), "pier": new(int)}
	freed := map[*int]int{}
	letGoOfAll(held, func(kept *int) { freed[kept]++ })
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

// retiredStep records when retired memory is freed, against the frame's begin.
type retiredStep struct {
	name  string
	steps *[]string
}

func (memory retiredStep) free() { *memory.steps = append(*memory.steps, "free "+memory.name) }

// Memory a renderer stops using in the middle of a frame (a pictures' texture outgrown, a texture
// whose picture changed, a mesh baked again) may still be read by a draw earlier in the same
// frame, which the GPU has not run yet. It is freed after the next BeginFrame has waited for the
// GPU, and once only.
func TestRetiredMemoryIsFreedAfterTheNextFramesBegin(test *testing.T) {
	var steps []string
	var queue releaseQueue
	queue.retire(retiredStep{"old atlas", &steps})
	queue.retire(retiredStep{"old bake", &steps})
	if len(steps) != 0 {
		test.Fatalf("retiring freed %v at once, want nothing before the next frame", steps)
	}
	queue.beginFrame(func() { steps = append(steps, "begin") })
	queue.retire(retiredStep{"old picture", &steps})
	queue.beginFrame(func() { steps = append(steps, "begin") })
	queue.beginFrame(func() { steps = append(steps, "begin") })
	want := []string{"begin", "free old atlas", "free old bake", "begin", "free old picture", "begin"}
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

// betweenFrames are the exported functions that start, end or stop the frames. The walk starts at
// none of them, and stops at each: what Draw calls after BeginFrame is a frame of its own.
var betweenFrames = []string{"BeginFrame", "EndFrame", "Close"}

// freedByTheProgram are the exported functions a program calls between frames to free what it made
// itself (Shader.Free, VertexBuffer.Free; their comments say so). The walk starts at none of them,
// but goes through them: a renderer that calls one inside a frame frees inside it.
var freedByTheProgram = []string{"Free"}

// freedSafelyInAFrame are what runs inside a frame and frees GPU memory no draw of the frame reads,
// with why: a function, whose every free is safe, or one call, "caller → callee". The walk does
// not go on through them.
var freedSafelyInAFrame = map[string]string{
	"nextFrame":                       "it frees what no draw used for forgetAfter frames",
	"growLinear":                      "a list's buffer grows before the list is drawn, and each list is drawn once a frame",
	"prepare":                         "it frees only the lights' textures it has just made, which nothing has drawn with",
	"NewFlatRenderer → Free":          "a renderer that fails to be made frees the shader it has just loaded, never drawn with",
	"uploadPieces → freeLinearMemory": "when linear memory runs out, it frees the half of a piece it has just copied, which no draw was given",
	"NewSceneRenderer → Free":         "a renderer that fails to be made frees the shaders it has just loaded, never drawn with",
}

// Memory a draw of the frame may still read must not be freed inside that frame: the GPU runs the
// frame's draws only after EndFrame. Every path from an exported function a program may call
// inside a frame to a C call that frees or deletes is found, so a new one cannot slip by; it
// retires the memory instead (released.retire), or freedSafelyInAFrame says why it may free it.
func TestEveryFreeInsideAFrameIsOfMemoryNoDrawOfTheFrameReads(test *testing.T) {
	for _, path := range pathsToFrees(callGraphOf(test, ".")) {
		test.Errorf("%s frees GPU memory inside a frame: retire it, or say in freedSafelyInAFrame why no draw reads it", strings.Join(path, " → "))
	}
}

// A shader or buffer freed in the middle of a frame is freed while a draw of the frame may read it,
// whatever the name of the method that frees it. The search for frees must find such a call, so a
// copy of the package whose PaintOver frees its renderer's shader must show a path to a free.
func TestTheSearchForFreesInsideAFrameSeesAShaderFreedInAPaint(test *testing.T) {
	folder := test.TempDir()
	copyPackageWith(test, folder, "flat.go", "\twidth, height := surface.size()\n", "\twidth, height := surface.size()\n\trenderer.shader.Free()\n")
	checkAPathPasses(test, folder, "PaintOver")
}

// A function kept in a field and called through it frees as much as when it is called by name,
// whatever the field is named: the walk follows what was put in the field, even where it is put
// in a function no frame calls.
func TestTheSearchForFreesFollowsAFunctionKeptInAField(test *testing.T) {
	folder := test.TempDir()
	copyPackageWith(test, folder, "flat.go", "\tlights lightPass", "\tletGo func(*C.C3D_Tex)\n\tlights lightPass")
	replaceInCopy(test, folder, "flat.go", "\twidth, height := surface.size()\n", "\twidth, height := surface.size()\n\trenderer.letGo(renderer.texture)\n")
	replaceInCopy(test, folder, "flat_textures.go", "\nfunc freeTexture(", "\nfunc (renderer *FlatRenderer) keep() { renderer.letGo = freeTexture }\n\nfunc freeTexture(")
	checkAPathPasses(test, folder, "field letGo")
}

// checkAPathPasses fails the test unless the search for frees in the package's sources in folder
// finds a path through the function named.
func checkAPathPasses(test *testing.T, folder, function string) {
	test.Helper()
	paths := pathsToFrees(callGraphOf(test, folder))
	for _, path := range paths {
		if slices.Contains(path, function) {
			return
		}
	}
	test.Errorf("no path to a free passes %s; the paths are %v", function, paths)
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
		if err := os.WriteFile(filepath.Join(folder, path), content, 0o600); err != nil {
			test.Fatal(err)
		}
	}
	replaceInCopy(test, folder, name, old, new)
}

// replaceInCopy replaces old with new, once, in a file of the copy in folder.
func replaceInCopy(test *testing.T, folder, name, old, new string) {
	test.Helper()
	path := filepath.Join(folder, name)
	content, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	if !strings.Contains(string(content), old) {
		test.Fatalf("%s does not say %q", name, old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(content), old, new, 1)), 0o600); err != nil {
		test.Fatal(err)
	}
}

// pathsToFrees walks from each exported function a program may call inside a frame, and gives the
// path to each function that frees, once, unless the path takes a step freedSafelyInAFrame.
func pathsToFrees(graph callGraph) [][]string {
	var paths [][]string
	visited := map[types.Object]bool{}
	var walk func(path []types.Object)
	walk = func(path []types.Object) {
		reached := path[len(path)-1]
		calls, names := graph[reached], namesOf(path)
		if calls == nil || visited[reached] || len(path) > 1 && (slices.Contains(betweenFrames, reached.Name()) || safeStep(names)) {
			return
		}
		visited[reached] = true
		if calls.frees {
			paths = append(paths, names)
		}
		for _, callee := range calls.calls {
			walk(append(path, callee))
		}
	}
	for _, root := range graph.roots() {
		walk([]types.Object{root})
	}
	return paths
}

// roots are the exported functions and methods a program may call inside a frame, in the order
// they are written.
func (graph callGraph) roots() []types.Object {
	var roots []types.Object
	for object := range graph {
		_, isFunction := object.(*types.Func)
		name := object.Name()
		if isFunction && object.Exported() && !slices.Contains(betweenFrames, name) && !slices.Contains(freedByTheProgram, name) {
			roots = append(roots, object)
		}
	}
	slices.SortFunc(roots, func(first, second types.Object) int { return int(first.Pos() - second.Pos()) })
	return roots
}

// namesOf names each step of a path: a function or method by its name, a field by "field" and its.
func namesOf(path []types.Object) []string {
	names := make([]string, len(path))
	for index, object := range path {
		names[index] = object.Name()
		if _, isFunction := object.(*types.Func); !isFunction {
			names[index] = "field " + object.Name()
		}
	}
	return names
}

// safeStep tells whether the last step of a path, or the function it reaches, is freedSafelyInAFrame.
func safeStep(path []string) bool {
	callee := path[len(path)-1]
	return freedSafelyInAFrame[callee] != "" || freedSafelyInAFrame[path[len(path)-2]+" → "+callee] != ""
}

// callGraph is the package's functions, methods and struct fields of function type, each with what
// it may call: every function or method of the package its body names, called or kept to be called
// later (draw := renderer.drawBaked, letGo := shader.Free), and every function field it calls
// through. A field's node calls what is put in it. Types resolve each name to its one object, so a
// field is found by its type, whatever its name, and two methods called free are two.
type callGraph map[types.Object]*functionCalls

// functionCalls is what a function, or a field of function type, may call, and whether it calls C
// to free or delete something itself.
type functionCalls struct {
	calls []types.Object
	frees bool
}

// callGraphOf type-checks the package's sources in folder and reads them into a callGraph.
func callGraphOf(test *testing.T, folder string) callGraph {
	test.Helper()
	files := token.NewFileSet()
	parsed := parsedInto(test, files, folder)
	information := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	checker := types.Config{Importer: importer.ForCompiler(files, "source", nil), FakeImportC: true,
		// cgo's C is faked, its names typeless: the errors are about expressions of C's, which the
		// walk does not need, so they are left out rather than stopping the check
		Error: func(error) {}}
	checked, _ := checker.Check("nintendo3ds", files, parsed, information) // its errors went to Error
	reader := packageReader{graph: callGraph{}, information: information, checked: checked, byName: calleesByName(information, checked)}
	for _, function := range functionsIn(parsed) {
		reader.read(information.Defs[function.Name], function.Body)
	}
	return reader.graph
}

// packageReader reads a type-checked package's bodies into a callGraph.
type packageReader struct {
	graph       callGraph
	information *types.Info
	checked     *types.Package
	// byName are the package's methods and function fields by name, for a selector types could not
	// resolve, as one on a generic made with C's typeless types: it reaches every method and
	// function field of that name
	byName map[string][]types.Object
}

// node is an object's calls, made empty the first time.
func (graph callGraph) node(object types.Object) *functionCalls {
	if graph[object] == nil {
		graph[object] = &functionCalls{}
	}
	return graph[object]
}

// read adds what a body names to its owner's calls, and what it puts in function fields to theirs.
func (reader packageReader) read(owner types.Object, body ast.Node) {
	calls := reader.graph.node(owner)
	ast.Inspect(body, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.CompositeLit:
			reader.readLiteral(owner, value)
			return false
		case *ast.AssignStmt:
			return !reader.keptInFields(value)
		case *ast.CallExpr:
			calls.frees = calls.frees || freesInC(value)
		case *ast.SelectorExpr:
			if reader.information.Uses[value.Sel] == nil && nameOf(value.X) != "C" {
				calls.calls = append(calls.calls, reader.byName[value.Sel.Name]...)
			}
		case *ast.Ident:
			if callee := calleeOf(reader.information.Uses[value], reader.checked); callee != nil {
				calls.calls = append(calls.calls, callee)
			}
		}
		return true
	})
}

// readLiteral reads a composite literal: what it puts in fields of function type goes to the
// fields' nodes, the rest to its owner's.
func (reader packageReader) readLiteral(owner types.Object, literal *ast.CompositeLit) {
	fields := structFieldsOf(literal.Type, reader.information)
	for _, element := range literal.Elts {
		if pair, isPair := element.(*ast.KeyValueExpr); isPair && functionField(fields[nameOf(pair.Key)]) != nil {
			reader.read(functionField(fields[nameOf(pair.Key)]), pair.Value)
			continue
		}
		reader.read(owner, element)
	}
}

// keptInFields reads an assignment of values to fields of function type into the fields' nodes,
// and tells whether it was one.
func (reader packageReader) keptInFields(assignment *ast.AssignStmt) bool {
	kept := false
	for index, left := range assignment.Lhs {
		target, isSelector := left.(*ast.SelectorExpr)
		if !isSelector || index >= len(assignment.Rhs) || functionField(reader.information.Uses[target.Sel]) == nil {
			continue
		}
		reader.read(functionField(reader.information.Uses[target.Sel]), assignment.Rhs[index])
		kept = true
	}
	return kept
}

// calleesByName are the package's methods and struct fields of function type, by name.
func calleesByName(information *types.Info, checked *types.Package) map[string][]types.Object {
	byName := map[string][]types.Object{}
	for _, object := range information.Defs {
		if callee := calleeOf(object, checked); callee != nil {
			byName[callee.Name()] = append(byName[callee.Name()], callee)
		}
	}
	return byName
}

// structFieldsOf are the fields of the struct a literal's type names, by name. They are found by
// the type's name, as declared: a generic made with C's typeless types (a list of *C.C3D_Tex) has no
// fields once instantiated here.
func structFieldsOf(typeExpression ast.Expr, information *types.Info) map[string]types.Object {
	for {
		switch named := typeExpression.(type) {
		case *ast.IndexExpr:
			typeExpression = named.X
		case *ast.IndexListExpr:
			typeExpression = named.X
		case *ast.Ident:
			return fieldsOfType(information.Uses[named])
		default:
			return nil
		}
	}
}

// fieldsOfType are the fields, by name, of a struct type's declaration; nil for anything else.
func fieldsOfType(object types.Object) map[string]types.Object {
	declared, isType := object.(*types.TypeName)
	if !isType {
		return nil
	}
	structure, isStruct := declared.Type().Underlying().(*types.Struct)
	if !isStruct {
		return nil
	}
	fields := map[string]types.Object{}
	for index := range structure.NumFields() {
		fields[structure.Field(index).Name()] = structure.Field(index)
	}
	return fields
}

// nameOf is an identifier's name, or "" for anything else.
func nameOf(expression ast.Expr) string {
	if name, isName := expression.(*ast.Ident); isName {
		return name.Name
	}
	return ""
}

// calleeOf is what naming an object may call: a function or method of the package, or a field of
// function type; nil for anything else.
func calleeOf(object types.Object, checked *types.Package) types.Object {
	if function, isFunction := object.(*types.Func); isFunction && function.Pkg() == checked {
		return function.Origin()
	}
	return functionField(object)
}

// functionField is a struct field of function type, as declared (not as a generic type
// instantiates it), or nil.
func functionField(object types.Object) types.Object {
	field, isVariable := object.(*types.Var)
	if !isVariable || !field.IsField() {
		return nil
	}
	if _, isSignature := field.Type().Underlying().(*types.Signature); !isSignature {
		return nil
	}
	return field.Origin()
}

// freesInC tells whether a call is to C, to free or delete something. C.free gives back a C
// string's memory, not the GPU's.
func freesInC(call *ast.CallExpr) bool {
	function, isSelector := call.Fun.(*ast.SelectorExpr)
	if !isSelector {
		return false
	}
	if receiver, isName := function.X.(*ast.Ident); !isName || receiver.Name != "C" {
		return false
	}
	callee := strings.ToLower(function.Sel.Name)
	return callee != "free" && (strings.Contains(callee, "free") || strings.Contains(callee, "delete"))
}

// A function or a method kept in a local variable and called through it frees as much as when it
// is called by name: the walk must see the free behind the variable too. drawCommand already keeps
// drawBaked or drawShaded in a local, draw, so a free in drawBaked must be found as well. Each
// change is a file of the copy, what it says, and what it says instead.
var freesThroughALocal = map[string][3]string{
	"a function in a local": {"flat.go", "\twidth, height := surface.size()\n", "\twidth, height := surface.size()\n\tletGo := freeTexture\n\tletGo(renderer.texture)\n"},
	"a method value":        {"flat.go", "\twidth, height := surface.size()\n", "\twidth, height := surface.size()\n\tletGo := renderer.shader.Free\n\tletGo()\n"},
	"drawCommand's draw":    {"scene_commands.go", "\tkey := bakeKey{\n", "\tC.freeTexture(nil)\n\tkey := bakeKey{\n"},
}

func TestTheSearchForFreesFollowsAFunctionKeptInALocal(test *testing.T) {
	passing := map[string]string{"flat.go": "PaintOver", "scene_commands.go": "drawBaked"}
	for name, change := range freesThroughALocal {
		test.Run(name, func(test *testing.T) {
			folder := test.TempDir()
			copyPackageWith(test, folder, change[0], change[1], change[2])
			checkAPathPasses(test, folder, passing[change[0]])
		})
	}
}

// guardedRelease is a method that lets go of memory, once: the field it keeps, and the call that
// lets go.
type guardedRelease struct {
	receiver, method, field, letGo string
}

// A renderer's Release and a Shader's or VertexBuffer's Free let go once: a second call does
// nothing, as the memory may belong to something else since (a renderer queued twice would free
// its textures and meshes twice at the next BeginFrame). Those files build only for the console,
// so their sources are read here: each must test its field, set it, and only then let go.
func TestReleaseAndFreeLetGoOnlyTheFirstTime(test *testing.T) {
	methods := map[string]*ast.FuncDecl{}
	for _, function := range functionsOf(test, ".") {
		if function.Recv != nil {
			methods[receiverTypeOf(function)+"."+function.Name.Name] = function
		}
	}
	for _, guarded := range []guardedRelease{
		{"SceneRenderer", "Release", "isReleased", "add"},
		{"FlatRenderer", "Release", "isReleased", "add"},
		{"Shader", "Free", "freed", "freeShader"},
		{"VertexBuffer", "Free", "freed", "linearFree"},
	} {
		function, found := methods[guarded.receiver+"."+guarded.method]
		if !found {
			test.Errorf("%s.%s is gone: this test has nothing to check", guarded.receiver, guarded.method)
			continue
		}
		if !letsGoOnce(function, guarded) {
			test.Errorf("%s.%s may call %s again: it must return when %s is set, and set it first",
				guarded.receiver, guarded.method, guarded.letGo, guarded.field)
		}
	}
}

// receiverTypeOf is the name of a method's receiver type, without its star.
func receiverTypeOf(function *ast.FuncDecl) string {
	receiver := function.Recv.List[0].Type
	if star, isPointer := receiver.(*ast.StarExpr); isPointer {
		receiver = star.X
	}
	if name, isName := receiver.(*ast.Ident); isName {
		return name.Name
	}
	return ""
}

// letsGoOnce tells whether a method lets go only after it found its field unset and set it, in one
// of the two shapes the package writes: `if recv.field { return }; recv.field = true; letGo()`, or
// `if !recv.field { recv.field = true; letGo() }`.
func letsGoOnce(function *ast.FuncDecl, guarded guardedRelease) bool {
	receiver := function.Recv.List[0].Names[0].Name
	isField := func(expression ast.Expr) bool {
		selector, isSelector := expression.(*ast.SelectorExpr)
		if !isSelector {
			return false
		}
		owner, isName := selector.X.(*ast.Ident)
		return isName && owner.Name == receiver && selector.Sel.Name == guarded.field
	}
	setsField := func(statement ast.Stmt) bool {
		assignment, isAssignment := statement.(*ast.AssignStmt)
		if !isAssignment || len(assignment.Lhs) != 1 || !isField(assignment.Lhs[0]) {
			return false
		}
		value, isName := assignment.Rhs[0].(*ast.Ident)
		return isName && value.Name == "true"
	}
	returnedWhenSet, set := false, false
	for _, statement := range function.Body.List {
		branch, isIf := statement.(*ast.IfStmt)
		switch {
		case isIf && isField(branch.Cond) && len(branch.Body.List) == 1:
			_, returns := branch.Body.List[0].(*ast.ReturnStmt)
			returnedWhenSet = returnedWhenSet || returns
		case isIf && isNegated(branch.Cond, isField):
			if guardedBlockLetsGo(branch.Body.List, setsField, guarded.letGo) {
				return !calledOutside(function.Body.List, statement, guarded.letGo)
			}
		case setsField(statement):
			set = returnedWhenSet
		case calls(statement, guarded.letGo):
			return set
		}
	}
	return false
}

// isNegated tells whether condition is `!expression` for an expression isField accepts.
func isNegated(condition ast.Expr, isField func(ast.Expr) bool) bool {
	negation, isUnary := condition.(*ast.UnaryExpr)
	return isUnary && negation.Op == token.NOT && isField(negation.X)
}

// guardedBlockLetsGo tells whether a block sets the field before it lets go.
func guardedBlockLetsGo(block []ast.Stmt, setsField func(ast.Stmt) bool, letGo string) bool {
	set := false
	for _, statement := range block {
		if setsField(statement) {
			set = true
		}
		if calls(statement, letGo) {
			return set
		}
	}
	return false
}

// calledOutside tells whether a statement of body other than guard lets go.
func calledOutside(body []ast.Stmt, guard ast.Stmt, letGo string) bool {
	for _, statement := range body {
		if statement != guard && calls(statement, letGo) {
			return true
		}
	}
	return false
}
