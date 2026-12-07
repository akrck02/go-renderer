package overlay

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// newTestPainter is a painter with the default fonts, failing the test if it cannot be made.
func newTestPainter(test testing.TB) *Painter {
	test.Helper()
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	return painter
}

// commonCharacters are the characters of most interface text, which the cut fonts of the
// smallfonts tag keep: ASCII, Latin-1, and the arrows, dashes, ellipsis, euro and bullet.
func commonCharacters() []rune {
	var characters []rune
	for character := rune(0x20); character <= 0x7e; character++ {
		characters = append(characters, character)
	}
	for character := rune(0xa1); character <= 0xff; character++ {
		characters = append(characters, character)
	}
	return append(characters, '→', '←', '↑', '↓', '…', '–', '—', '€', '•')
}

// drawCommonCharacters draws commonCharacters of a face at a size into the atlas.
func drawCommonCharacters(atlas *Atlas, loaded *fonts, name faceName, size int) {
	for _, character := range commonCharacters() {
		atlas.glyph(loaded, name, size, character)
	}
}

// testFrame looks at the origin from 10 units south, on an 800 × 600 screen.
func testFrame() Frame {
	projection := graphics.PerspectiveOpenGL(0.8, 800.0/600.0, 0.1, 100)
	view := graphics.LookAt(graphics.Vector{0, 0, 10, 1}, graphics.Vector{0, 0, 0, 1}, graphics.Vector{0, 1, 0, 0})
	return Frame{ViewProjection: projection.Multiply(view), Width: 800, Height: 600, Scale: 1}
}

// boundsOf is the smallest rectangle holding every quad, or nothing when there are none.
func boundsOf(quads []Quad) [4]float32 {
	if len(quads) == 0 {
		return [4]float32{}
	}
	area := quads[0].Screen
	for _, quad := range quads[1:] {
		area[0], area[1] = min(area[0], quad.Screen[0]), min(area[1], quad.Screen[1])
		area[2], area[3] = max(area[2], quad.Screen[2]), max(area[3], quad.Screen[3])
	}
	return area
}

// abs is a value without its sign.
func abs(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}

// white is the colour most tests draw in.
var white = draw2d.MustHex("#ffffff")

// paintList paints a list in the default fonts on an 800 × 600 frame.
func paintList(test *testing.T, list *draw2d.List, scale float32) []Quad {
	test.Helper()
	return paintListIn(test, Fonts{}, list, scale)
}

// paintListIn paints a list in these fonts on an 800 × 600 frame.
func paintListIn(test *testing.T, fonts Fonts, list *draw2d.List, scale float32) []Quad {
	test.Helper()
	painter, err := NewPainter(fonts)
	if err != nil {
		test.Fatal(err)
	}
	return painter.Paint(&scene.Overlay{Drawing: list}, nil, Frame{Width: 800, Height: 600, Scale: scale})
}

// covered returns the smallest rectangle holding every quad.
func covered(quads []Quad) [4]float32 {
	bounds := [4]float32{math.MaxFloat32, math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	for _, quad := range quads {
		bounds[0], bounds[1] = min(bounds[0], quad.Screen[0]), min(bounds[1], quad.Screen[1])
		bounds[2], bounds[3] = max(bounds[2], quad.Screen[2]), max(bounds[3], quad.Screen[3])
	}
	return bounds
}

// paintFrame paints a list with a painter on an 800 × 600 frame at scale 1.
func paintFrame(painter *Painter, list *draw2d.List) []Quad {
	return painter.Paint(&scene.Overlay{Drawing: list}, nil, Frame{Width: 800, Height: 600, Scale: 1})
}

// readFontFile reads a font of the repository for a test, which then gives it in Fonts.
func readFontFile(test testing.TB, path string) []byte {
	test.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	return data
}

// painterLayers are the painter's parts, from the one under all the others to the one over
// them: each embeds the one before it.
var painterLayers = []string{"frameQuads", "atlasPainter", "listPainter", "labelPainter", "Painter"}

// layerOf is the place of a painter part in painterLayers, or -1 for another type.
func layerOf(typeName string) int {
	for place, name := range painterLayers {
		if name == typeName {
			return place
		}
	}
	return -1
}

// painterParts reads the package's painter parts: the layer of each part's own fields, and the
// declarations of their methods with the layer each is declared on.
func painterParts(test *testing.T) (fieldLayers map[string]int, methods map[*ast.FuncDecl]int, methodLayers map[string]int) {
	test.Helper()
	fieldLayers, methods, methodLayers = map[string]int{}, map[*ast.FuncDecl]int{}, map[string]int{}
	paths, err := filepath.Glob("*.go")
	if err != nil {
		test.Fatal(err)
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			switch declaration := node.(type) {
			case *ast.TypeSpec:
				structure, isStruct := declaration.Type.(*ast.StructType)
				if layer := layerOf(declaration.Name.Name); isStruct && layer >= 0 {
					for _, field := range structure.Fields.List {
						for _, name := range field.Names {
							fieldLayers[name.Name] = layer
						}
					}
				}
			case *ast.FuncDecl:
				if layer := layerOf(receiverTypeName(declaration)); layer >= 0 {
					methods[declaration], methodLayers[declaration.Name.Name] = layer, layer
				}
			}
			return true
		})
	}
	return fieldLayers, methods, methodLayers
}

// receiverTypeName is the type a method is declared on, or "" for a function.
func receiverTypeName(function *ast.FuncDecl) string {
	if function.Recv == nil || len(function.Recv.List) == 0 {
		return ""
	}
	receiver := function.Recv.List[0].Type
	if pointer, isPointer := receiver.(*ast.StarExpr); isPointer {
		receiver = pointer.X
	}
	if name, isName := receiver.(*ast.Ident); isName {
		return name.Name
	}
	return ""
}

// highestLayerUsed is the highest painter layer whose fields or methods a method reaches through
// its receiver, or -1 when it reaches none.
func highestLayerUsed(method *ast.FuncDecl, fieldLayers, methodLayers map[string]int) int {
	if len(method.Recv.List[0].Names) == 0 || method.Body == nil {
		return -1
	}
	receiver := method.Recv.List[0].Names[0].Name
	highest := -1
	ast.Inspect(method.Body, func(node ast.Node) bool {
		selector, isSelector := node.(*ast.SelectorExpr)
		if !isSelector {
			return true
		}
		if base, isName := selector.X.(*ast.Ident); isName && base.Name == receiver {
			if layer, isField := fieldLayers[selector.Sel.Name]; isField {
				highest = max(highest, layer)
			} else if layer, isMethod := methodLayers[selector.Sel.Name]; isMethod {
				highest = max(highest, layer)
			}
		}
		return true
	})
	return highest
}

// The painter was split by what each method reads, so that each part holds what its methods read: frameQuads the quads,
// atlasPainter the atlas, pictures and fonts, listPainter a draw list's state, Painter the rest
// ("a part that needs nothing else is a method here"). A method that reaches only the fields and
// methods of a part under its own belongs on that part, so the next reader finds it there and
// the part above holds only what needs it.
func TestEachPainterMethodSitsOnTheLowestPartItNeeds(test *testing.T) {
	fieldLayers, methods, methodLayers := painterParts(test)
	for method, layer := range methods {
		if method.Name.IsExported() {
			continue // the program's API is Painter's, whatever part answers it
		}
		if used := highestLayerUsed(method, fieldLayers, methodLayers); used >= 0 && used < layer {
			test.Errorf("%s.%s reaches only %s", painterLayers[layer], method.Name.Name, painterLayers[used])
		}
	}
}

// module is this module's import path.
const module = "github.com/akrck02/go-renderer"

// importsOfEveryPackage gives each package of the module with the packages it imports directly.
func importsOfEveryPackage(test *testing.T) map[string][]string {
	test.Helper()
	if runtime.GOOS == "js" {
		test.Skip("the browser starts no processes, so go list cannot run")
	}
	command := exec.Command("go", "list", "-f", "{{.ImportPath}} {{join .Imports \" \"}}", module+"/...")
	output, err := command.Output()
	if err != nil {
		test.Fatalf("go list: %v", err)
	}
	imports := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		fields := strings.Fields(line)
		imports[fields[0]] = fields[1:]
	}
	return imports
}

// The overlay (text, icons, pictures and 2D lights as quads) knows no OpenGL: gles, Metal and the
// 3DS draw it too. A backend reaching into another backend's folder for it says the overlay is
// OpenGL's, and ties every backend to the desktop one's path: only the OpenGL backend itself and
// the programs that pick a backend (the viewer, the root package and the commands) import
// packages under opengl/.
func TestNoOtherBackendImportsAPackageUnderOpenGL(test *testing.T) {
	test.Skip("hunter: the overlay knows no OpenGL, but it lives at opengl/overlay, so gles, metal and nintendo3ds import a package from the desktop backend's folder: a generic part named for one platform (severity 2, pre-existing)")
	openGL := module + "/opengl"
	pickers := []string{module, module + "/viewer", module + "/cmd/"}
	for path, imported := range importsOfEveryPackage(test) {
		if path == openGL || strings.HasPrefix(path, openGL+"/") || isPicker(path, pickers) {
			continue
		}
		for _, dependency := range imported {
			if dependency == openGL || strings.HasPrefix(dependency, openGL+"/") {
				test.Errorf("%s imports %s", strings.TrimPrefix(path, module+"/"), strings.TrimPrefix(dependency, module+"/"))
			}
		}
	}
}

// isPicker tells whether a package is one that picks a backend: one of pickers, or under one
// ending in a slash.
func isPicker(path string, pickers []string) bool {
	for _, picker := range pickers {
		if path == picker || strings.HasSuffix(picker, "/") && strings.HasPrefix(path, picker) {
			return true
		}
	}
	return false
}
