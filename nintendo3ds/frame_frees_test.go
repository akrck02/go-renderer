package nintendo3ds

import (
	"go/ast"
	"go/importer"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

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
	"freeBefore":                      "it frees only what earlier frames retired, after BeginFrame waited for the GPU",
	"nextFrame":                       "it frees what earlier frames retired, and what no draw used for forgetAfter frames",
	"growLinear":                      "a list's buffer grows before the list is drawn, and each list is drawn once a frame",
	"prepare":                         "it frees only the lights' textures it has just made, which nothing has drawn with",
	"NewFlatRenderer → Free":          "a renderer that fails to be made frees the shader it has just loaded, never drawn with",
	"uploadPieces → freeLinearMemory": "when linear memory runs out, it frees the half of a piece it has just copied, which no draw was given",
	"NewSceneRenderer → Free":         "a renderer that fails to be made frees the shaders it has just loaded, never drawn with",
}

// Memory a draw of the frame may still read must not be freed inside that frame: the GPU runs the
// frame's draws only after EndFrame. Every path from an exported function a program may call
// inside a frame to a C call that frees or deletes is found, so a new one cannot slip by; it
// retires the memory instead (retiredMemory), or freedSafelyInAFrame says why it may free it.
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
	copyPackageWith(test, folder, "flat.go", "\trenderer.layer.Drawing = list\n", "\trenderer.layer.Drawing = list\n\trenderer.shader.Free()\n")
	checkAPathPasses(test, folder, "PaintOver")
}

// A function kept in a field and called through it frees as much as when it is called by name,
// whatever the field is named: the walk follows what was put in the field.
func TestTheSearchForFreesFollowsAFunctionKeptInAField(test *testing.T) {
	folder := test.TempDir()
	copyPackageWith(test, folder, "held.go", "\tfree  func(Held)\n", "\tletGo func(Held)\n")
	replaceInCopy(test, folder, "held.go", "retired.free(thing)", "retired.letGo(thing)")
	replaceInCopy(test, folder, "flat.go", "{free: freeFlatTexture}", "{letGo: freeFlatTexture}")
	replaceInCopy(test, folder, "scene_textures.go", "{free: freeSurfaceTexture}", "{letGo: freeSurfaceTexture}")
	replaceInCopy(test, folder, "meshes_on_gpu.go", "{free: (*meshOnGPU).free}", "{letGo: (*meshOnGPU).free}")
	replaceInCopy(test, folder, "flat.go", "\t\trenderer.retiredTextures.freeBefore(frameNumber)\n", "\t\trenderer.retiredTextures.freeAll()\n")
	checkAPathPasses(test, folder, "freeFlatTexture")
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
	// resolve: retiredTextures.freeAll(), on a generic made with C's typeless *C.C3D_Tex, reaches
	// every method and function field called freeAll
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
// the type's name, as declared: a generic made with C's typeless types (retiredMemory[*C.C3D_Tex])
// has no fields once instantiated here.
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
	"a function in a local": {"flat.go", "\trenderer.layer.Drawing = list\n", "\trenderer.layer.Drawing = list\n\tletGo := freeFlatTexture\n\tletGo(renderer.texture)\n"},
	"a method value":        {"flat.go", "\trenderer.layer.Drawing = list\n", "\trenderer.layer.Drawing = list\n\tletGo := renderer.shader.Free\n\tletGo()\n"},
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
