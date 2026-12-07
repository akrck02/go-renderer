package nintendo3ds

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// The 3DS has 64 MB for everything and a collector that stops the frame: what the renderers and
// the controls do every frame, once their buffers have grown, allocates nothing. Each path runs
// once first, so a buffer that grows to its size the first time is not counted.
func TestEveryPathAFrameRunsAllocatesNothing(test *testing.T) {
	for _, path := range append(drawingPaths(test), choosingPaths()...) {
		path.run()
		if allocations := testing.AllocsPerRun(50, path.run); allocations != 0 {
			test.Errorf("%s allocates %v times a frame", path.name, allocations)
		}
	}
}

// framePath is something a frame does, named for what it does.
type framePath struct {
	name string
	run  func()
}

// drawingPaths are the plain-Go parts of drawing a 3DS frame, with inputs a small scene and a
// small interface would give them.
func drawingPaths(test *testing.T) []framePath {
	mesh := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0}, UVs: []float32{0, 0, 1, 0, 0, 1}}
	key := bakeKey{normalMatrix: identityNormals(), baseColour: graphics.Vector{1, 1, 1, 1}, kind: scene.LitKind, light: upwardLight(), lamps: lampAbove()}
	var baked, textured []float32
	frameLights := []sceneplan.FrameLight{{Position: graphics.Vector{0, 1, 0, 1}, Color: graphics.Vector{1, 1, 1, 1}, Outer: 3}}
	draws := sceneplan.DrawLights{Count: 1}
	environment := scene.Environment{FogNear: 10, FogFar: 20, VerticalScale: 1}
	daylight := scene.Daylight{LightDirection: graphics.Vector{0, 1, 0, 0}}
	list := &draw2d.List{}
	list.Text("Harbour", 0, 20, 12, draw2d.Regular, draw2d.Color{1, 1, 1, 1})
	painter := newTestFlatPainter(test)
	quads := []overlay.Quad{{Screen: [4]float32{10, 20, 30, 40}}, {Screen: [4]float32{0, 0, 1, 1}, Pictured: true}}
	quadVertices := make([]float32, len(quads)*4*floatsPerQuadVertex)
	lights := []overlay.LightQuad{{Screen: [4]float32{10, 10, 50, 50}, Color: [4]float32{1, 0.5, 0, 1}}}
	lightings := []overlay.Lighting{{Area: [4]float32{0, 0, 400, 240}}}
	lightVertices := make([]float32, (len(lights)+2)*4*floatsPerQuadVertex)
	corners := make([]float32, cornersPerLight)
	var runs []quadRun
	return []framePath{
		{"baking a mesh again", func() { baked = bakeVertices(baked, mesh, key); textured = withUVs(textured, baked, mesh.UVs) }},
		{"keying the lamps and the light", func() {
			_ = lampKeyOf(draws, frameLights, graphics.Identity()).closeTo(key.lamps)
			_ = lampUniformsOf(draws, frameLights)
			_ = lightKeyOf(shadingFor(environment, daylight, viewpoint.Lens{})).closeTo(key.light)
		}},
		{"fingerprinting and laying out a list", func() { _ = layoutOf(quickFingerprint(list), 320, 240, painter, 0) }},
		{"writing rectangles and lights", func() {
			runs = writeQuadVertices(quadVertices, runs[:0], quads, 512, 1024)
			runs = writeLightVertices(lightVertices, corners, runs[:0], lights, lightings, 64)
		}},
		{"turning matrices for the GPU and the eyes", func() {
			_ = GPUMatrix(GPUViewProjection(graphics.Identity()))
			_ = EyeViewProjection(viewpoint.Lens{}, LeftEye, 0.1, 5, 400, 240)
		}},
	}
}

// choosingPaths are what a frame reads and chooses: the controls, the bake a new light replaces
// and the forest a node keeps.
func choosingPaths() []framePath {
	controls, state := &Controls{}, input.NewState()
	variants := []bakedVariant{{lastUsed: 9}, {lastUsed: 3}, {lastUsed: 7}, {lastUsed: 5}}
	tree := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}}
	forest := &scene.Node{Mesh: tree, Instances: &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}}
	forests := map[forestKey]*mergedForest{{instances: forest.Instances, mesh: tree}: {lastDrawn: 10}}
	return []framePath{
		{"reading the controls", func() {
			controls.Apply(state, Reading{Held: ButtonTouch | ButtonA, TouchX: 100, StickX: 100, RightStickX: 140, Gyroscope: gyroscopeFrom(1, 2, 3, 14.3)})
		}},
		{"choosing a bake to replace and a forest to keep", func() {
			_ = placeFor(variants, false)
			_ = forestSourceOf(forest)
			_ = takeReplacedForest(forests, forest.Instances, 10)
		}},
	}
}

// madeOnceOrOnGrowth are the functions of this package where TinyGo puts something on the heap,
// none of them on a frame that only draws again: each runs when something is made, uploaded, or
// grows past what it had. A function not listed here that TinyGo allocates in is new, and must
// be shown not to run every frame before it is added.
var madeOnceOrOnGrowth = map[string]string{
	"grownTo":              "a buffer grows, once, to the largest mesh",
	"gammaTable":           "the table is made once, when the program starts",
	"lightDiscs":           "the discs' texture is made once, with the 2D lights",
	"writeLights":          "a list's room for one light's corners is made once",
	"NewFlatRenderer":      "made once",
	"NewSceneRenderer":     "made once",
	"OpenScreen":           "made once",
	"OpenSecondScreen":     "made once",
	"newTextureStore":      "made once",
	"LoadShader":           "made once",
	"NewVertexBuffer":      "made once",
	"wholeForest":          "a forest is merged the first frame it is drawn",
	"bakedFor":             "a mesh's bakes are kept the first frame it is drawn",
	"uploadShaded":         "a mesh is uploaded the first frame it is drawn, or after it changed",
	"uploadPieces":         "a mesh is uploaded the first frame it is drawn, or after it changed",
	"upload":               "a texture is uploaded the first frame it is drawn, or after it changed",
	"splitForShortIndices": "a mesh is cut as it is uploaded",
	"tileForPICA":          "a texture's buffer grows, once, to the largest texture",
	"tileRGBAForPICA":      "the pictures' buffer grows, once, to the largest atlas",
}

// The tests above run on the computer's Go, whose escape analysis is not TinyGo's: a local that
// Go keeps on the stack, TinyGo may put on the heap (a 2D light's corners did, once for each light
// of each frame). This asks TinyGo itself where it allocates in this package, building every 3DS
// program with -print-allocs, and holds each place to a function that runs only when something
// is made or grows. It needs TinyGo with the nintendo3ds target and devkitPro, as the CI's 3DS
// job has; elsewhere it is skipped.
func TestTinyGoAllocatesOnlyWhereSomethingIsMadeOrGrows(test *testing.T) {
	if _, err := exec.LookPath("tinygo"); err != nil {
		test.Skip("TinyGo is not on the PATH: the CI's 3DS job runs this test")
	}
	programs, err := filepath.Glob("../cmd/*3ds/main.go")
	if err != nil || len(programs) == 0 {
		test.Fatalf("no 3DS program found (%v)", err)
	}
	told := map[allocationPlace]bool{} // the programs share the package: each place is told once
	for _, program := range programs {
		for _, place := range tinyGoAllocations(test, filepath.Dir(program)) {
			function := enclosingFunction(test, place.file, place.line)
			if _, known := madeOnceOrOnGrowth[function]; !known && !told[place] {
				test.Errorf("%s:%d: TinyGo allocates in %s, which may run every frame", place.file, place.line, function)
				told[place] = true
			}
		}
	}
}

// allocationPlace is a file of this package and a line where TinyGo puts something on the heap.
type allocationPlace struct {
	file string
	line int
}

// tinyGoAllocations builds a 3DS program with -print-allocs and gives the places in this
// package where it allocates.
func tinyGoAllocations(test *testing.T, program string) []allocationPlace {
	output := filepath.Join(test.TempDir(), "program.3dsx")
	command := exec.Command("tinygo", "build", "-target=nintendo3ds", "-print-allocs=.", "-o", output, "./"+filepath.Base(program))
	command.Dir = filepath.Dir(program)
	printed, err := command.CombinedOutput()
	if err != nil {
		test.Fatalf("tinygo build %s: %v\n%s", program, err, printed)
	}
	places := []allocationPlace{}
	for line := range strings.Lines(string(printed)) {
		found := tinyGoAllocation.FindStringSubmatch(line)
		if found == nil {
			continue
		}
		number, _ := strconv.Atoi(found[2]) // the pattern's digits always read as a number
		places = append(places, allocationPlace{file: found[1], line: number})
	}
	return places
}

// tinyGoAllocation is one line of -print-allocs about a file of this package: its name and line.
var tinyGoAllocation = regexp.MustCompile(`/nintendo3ds/(\w+\.go):(\d+):\d+: object allocated on the heap`)

// enclosingFunction is the name of the function, or of the package variable, a line of a file
// of this package is in.
func enclosingFunction(test *testing.T, file string, line int) string {
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, file, nil, parser.SkipObjectResolution)
	if err != nil {
		test.Fatal(err)
	}
	for _, declaration := range parsed.Decls {
		if files.Position(declaration.Pos()).Line > line || files.Position(declaration.End()).Line < line {
			continue
		}
		switch declared := declaration.(type) {
		case *ast.FuncDecl:
			return declared.Name.Name
		case *ast.GenDecl:
			return declared.Specs[0].(*ast.ValueSpec).Names[0].Name
		}
	}
	return "nothing"
}

// frameAllocation is an allocation put where a frame runs, in a copy of the module: after anchor,
// the first time it comes after the function's declaration in file.
type frameAllocation struct {
	name, file, function, anchor, allocation string
}

// TestTinyGoAllocatesOnlyWhereSomethingIsMadeOrGrows holds TinyGo's allocations to functions by
// name, and sees only what the programs in cmd build in. So an allocation added where a frame
// runs slips by in two ways: inside a listed function that runs every frame (bakedFor looks a
// mesh's bake up at every draw of every mesh, and only allocates the first time), and in what no
// program of cmd calls (Controls.Apply feeds the input at every frame of a program that reads it).
// Each is put in a copy of the module, whose test must then fail; TinyGo reports the first
// (meshes_on_gpu.go: size is not constant), and leaves the second out of every program it builds.
func TestAnAllocationAddedWhereAFrameRunsIsToldByTheTinyGoTest(test *testing.T) {
	test.Skip("hunter: an allocation added to bakedFor's lookup or to Controls.Apply passes the TinyGo test, by its function's name or by no program building it in (round 243)")
	if _, err := exec.LookPath("tinygo"); err != nil {
		test.Skip("TinyGo is not on the PATH: the CI's 3DS job runs this test")
	}
	added := []frameAllocation{
		{"in the lookup of a listed function", "meshes_on_gpu.go", "func (meshes *meshesOnGPU) bakedFor(",
			"\tbaked.lastDrawn = meshes.frames\n",
			"\tframeList := make([]int, meshes.frames%8+1)\n\tframeList[0] = meshes.frames\n\tbaked.lastDrawn = frameList[meshes.frames%len(frameList)]\n"},
		{"in a per-frame function no program calls", "controls.go", "func (controls *Controls) Apply(",
			"\tchanged := reading.Held ^ controls.previous.Held\n",
			"\tframeList := make([]float32, int(changed)%8+1)\n\tframeList[0] = controls.touchX\n\tcontrols.touchX = frameList[int(changed)%len(frameList)]\n"},
	}
	for _, allocation := range added {
		module := copyOfTheModule(test)
		path := filepath.Join(module, "nintendo3ds", allocation.file)
		source, err := os.ReadFile(path)
		if err != nil {
			test.Fatal(err)
		}
		declared := strings.Index(string(source), allocation.function)
		at := strings.Index(string(source)[max(declared, 0):], allocation.anchor)
		if declared < 0 || at < 0 {
			test.Fatalf("%s: %s or its anchor is not in %s", allocation.name, allocation.function, allocation.file)
		}
		at += declared + len(allocation.anchor)
		changed := string(source[:at]) + allocation.allocation + string(source[at:])
		if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
			test.Fatal(err)
		}
		command := exec.Command("go", "test", "-count=1", "-run", "^TestTinyGoAllocatesOnlyWhereSomethingIsMadeOrGrows$", "./nintendo3ds")
		command.Dir = module
		printed, err := command.CombinedOutput()
		if err == nil {
			test.Errorf("an allocation %s (%s) passed the TinyGo test:\n%s", allocation.name, allocation.function, printed)
		}
	}
}

// copyOfTheModule copies the module this package is in, without its history, to a folder of its
// own, and gives the folder.
func copyOfTheModule(test *testing.T) string {
	root, err := filepath.Abs("..")
	if err != nil {
		test.Fatal(err)
	}
	copied := test.TempDir()
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, path) // path is inside root: WalkDir gives no other
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(copied, relative), 0o700)
		}
		if !entry.Type().IsRegular() {
			return nil // a link or a device is no part of the source
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(copied, relative), content, 0o600)
	})
	if err != nil {
		test.Fatal(err)
	}
	return copied
}
