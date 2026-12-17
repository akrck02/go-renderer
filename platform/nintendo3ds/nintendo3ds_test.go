package nintendo3ds

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/overlay"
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
	key := bakeKey{normalMatrix: identityNormals(), baseColour: graphics.Vector{1, 1, 1, 1}, look: lookOf(&scene.Material{Kind: scene.LitKind}), light: upwardLight(), lamps: lampAbove()}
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

// TinyGo reports only what a program compiles in, and a path no program of cmd takes (the
// controls fed to the input, drawing in 3D) would never be reported. The program in
// testdata/everypath is built with them, for that: it must call every function and method this
// package exports.
func TestTheEveryPathProgramCallsEveryExportedFunction(test *testing.T) {
	positions := token.NewFileSet()
	called := map[string]bool{}
	program, err := parser.ParseFile(positions, filepath.Join(moduleRoot, everyPathProgram, "main.go"), nil, parser.SkipObjectResolution)
	if err != nil {
		test.Fatal(err)
	}
	ast.Inspect(program, func(node ast.Node) bool {
		if selector, isSelector := node.(*ast.SelectorExpr); isSelector {
			called[selector.Sel.Name] = true
		}
		return true
	})
	sources, err := filepath.Glob("*.go")
	if err != nil {
		test.Fatal(err)
	}
	for _, source := range sources {
		if strings.HasSuffix(source, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(positions, source, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		for _, declaration := range file.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if isFunction && function.Name.IsExported() && !called[function.Name.Name] {
				test.Errorf("%s: the every-path program does not call %s", source, function.Name.Name)
			}
		}
	}
}

// Hunter q, round 267: TestTheOverlayMakesGarbageOnlyWhereSomethingIsMadeOrGrowsUnderTinyGo holds
// only the folders textFolders names, compared whole (overlay/internal/fontfiles, not what is
// under it), and TinyGo's reports in any other folder are let through. The overlay's move wrote
// the helpers it took along under overlay/internal/, but not overlay/lucide, which every 3DS
// program builds (its 2,000 icon names, looked up whenever an icon is drawn); and it kept
// internal/deadkeys, which only Android's key reading imports, so that entry matches nothing. A
// folder named but never built, or built but not named, is one the guard silently does not hold:
// textFolders names only folders a 3DS program builds, and every one of the overlay's tree it
// builds.
func TestTextFoldersAreTheOverlaysPackagesThe3DSProgramsBuild(test *testing.T) {
	built := modulePackagesThe3DSProgramsBuild(test)
	for _, folder := range textFolders {
		if !slices.Contains(built, folder) {
			test.Errorf("textFolders names %s, which no 3DS program builds", folder)
		}
	}
	for _, folder := range built {
		if (folder == "overlay" || strings.HasPrefix(folder, "overlay/")) && !slices.Contains(textFolders, folder) {
			test.Errorf("the 3DS programs build %s, which textFolders leaves out", folder)
		}
	}
}

// modulePackagesThe3DSProgramsBuild are the folders, from the module's root, of the module's
// packages that the 3DS programs build, as go list finds them for the 3DS's build.
func modulePackagesThe3DSProgramsBuild(test *testing.T) []string {
	const module = "github.com/akrck02/go-renderer/"
	arguments := []string{"list", "-e", "-tags", "nintendo3ds", "-deps", "-f", "{{.ImportPath}}"}
	for _, program := range threeDSPrograms(test) {
		arguments = append(arguments, "./"+program)
	}
	command := exec.Command("go", arguments...)
	command.Dir = moduleRoot
	command.Env = append(os.Environ(), "GOOS=linux", "GOARCH=arm", "CGO_ENABLED=0")
	output, err := command.Output()
	if err != nil {
		test.Fatalf("go list: %v", err)
	}
	var folders []string
	for line := range strings.Lines(string(output)) {
		if folder, ours := strings.CutPrefix(strings.TrimSpace(line), module); ours && !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
	}
	return folders
}
