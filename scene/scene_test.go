package scene

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math"
	"regexp"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

func TestBoundsCoverVisibleMeshesAndInstanceOriginsInTheWorld(test *testing.T) {
	world := New()
	world.Nodes = []*Node{
		{Mesh: square(1), Children: []*Node{{Mesh: square(2), Transform: graphics.Translate(graphics.Vector{0, 0, -20, 0})}}},
		{Mesh: square(50), Hidden: true},
		{Mesh: square(0), Instances: &Instances{Transforms: []graphics.Matrix{graphics.Translate(graphics.Vector{30, 5, 0, 0})}}},
	}
	minimum, maximum := world.Bounds()
	if minimum != (graphics.Vector{0, 1, -20, 1}) || maximum != (graphics.Vector{30, 5, 10, 1}) {
		test.Fatalf("bounds %v to %v, want (0, 1, -20) to (30, 5, 10)", minimum, maximum)
	}
}

// A node that follows the camera (a sea, a sky dome) is everywhere the camera goes: it would
// stretch the bounds that cameras are fitted to as far as it reaches.
func TestANodeThatFollowsTheCameraIsLeftOutOfTheBounds(test *testing.T) {
	world := New()
	world.Nodes = []*Node{{Mesh: square(1)}, {Mesh: square(1000), FollowsCamera: true}}
	minimum, maximum := world.Bounds()
	if minimum != (graphics.Vector{0, 1, 0, 1}) || maximum != (graphics.Vector{10, 1, 10, 1}) {
		test.Errorf("bounds %v to %v, want the first square's (0, 1, 0) to (10, 1, 10)", minimum, maximum)
	}
}

// The built-in textures fade a cell's joints with a step whose high end is below its low end.
func TestSmoothStepGoesDownWhenHighIsBelowLow(test *testing.T) {
	if got := smoothStep(1.0, 0.0, 0.25); got != 0.84375 {
		test.Errorf("smoothStep(1, 0, 0.25) = %v, want 0.84375", got)
	}
	if got := smoothStep[float32](0, 1, 2); got != 1 {
		test.Errorf("smoothStep(0, 1, 2) = %v, want 1: past high stays at its end", got)
	}
}

// A step whose ends are the same has no range to ease across: it is a step at that point, 0
// before it and 1 from it on, as the other copies of smoothStep give, never 0/0's NaN.
func TestSmoothStepOfNoRangeIsAStep(test *testing.T) {
	for value, want := range map[float64]float64{0.4: 0, 0.5: 1, 0.6: 1} {
		if got := smoothStep(0.5, 0.5, value); got != want {
			test.Errorf("smoothStep(0.5, 0.5, %v) = %v, want %v", value, got, want)
		}
	}
}

// A vertex that is not finite (NaN, or infinite) is left out of a mesh's and a scene's bounds,
// which the others decide: one broken vertex must not make every camera framed by them NaN.
func TestVerticesThatAreNotFiniteAreLeftOutOfTheBounds(test *testing.T) {
	infinity := float32(math.Inf(1))
	mesh := &Mesh{Positions: []float32{0, 0, 0, float32(math.NaN()), 5, 0, 10, infinity, 0, 10, 10, 10}}
	minimum, maximum := mesh.Bounds()
	if minimum != (graphics.Vector{0, 0, 0, 1}) || maximum != (graphics.Vector{10, 10, 10, 1}) {
		test.Errorf("the mesh's bounds are %v to %v, want the finite vertices' 0 to 10", minimum, maximum)
	}
	world := New()
	world.Nodes = []*Node{{Transform: graphics.Identity(), Mesh: mesh}}
	if minimum, maximum = world.Bounds(); minimum != (graphics.Vector{0, 0, 0, 1}) || maximum != (graphics.Vector{10, 10, 10, 1}) {
		test.Errorf("the scene's bounds are %v to %v, want the finite vertices' 0 to 10", minimum, maximum)
	}
}

// Cameras and shadows are fitted to a scene's footprint, so it must be a number whatever the
// scene holds: a middle on the ground and a side, or a side of 0 the caller replaces when there is
// nothing to measure.
func TestAFootprintIsTheMiddleAndLongerSideOnTheGround(test *testing.T) {
	farthest := float32(math.MaxFloat32)
	near := float32(3e38) // with farthest, past float32's range when added
	nearAndFarthest := float32((float64(near) + float64(farthest)) / 2)
	cases := []struct {
		name             string
		minimum, maximum graphics.Vector
		middle           graphics.Vector
		side             float32
	}{
		{"a field", graphics.Vector{-10, -5, 0, 1}, graphics.Vector{30, 50, 20, 1}, graphics.Vector{10, 0, 10, 1}, 40},
		{"nothing", newBoundingBox().minimum, newBoundingBox().maximum, graphics.Vector{0, 0, 0, 1}, 0},
		{"a single point", graphics.Vector{1, 2, 3, 1}, graphics.Vector{1, 2, 3, 1}, graphics.Vector{1, 0, 3, 1}, 0},
		{"near float32's largest", graphics.Vector{near, 0, near, 1}, graphics.Vector{farthest, 0, farthest, 1},
			graphics.Vector{nearAndFarthest, 0, nearAndFarthest, 1}, farthest - near},
		{"past float32's range", graphics.Vector{-farthest, 0, 0, 1}, graphics.Vector{farthest, 0, 0, 1}, graphics.Vector{0, 0, 0, 1}, 0},
	}
	for _, each := range cases {
		middle, side := Footprint(each.minimum, each.maximum)
		if middle != each.middle || side != each.side {
			test.Errorf("%s: footprint %v, side %v, want %v, side %v", each.name, middle, side, each.middle, each.side)
		}
	}
}

// devices are the platforms the backends draw on, which the scene, read by all of them, must not
// be defined by.
var devices = regexp.MustCompile(`\b(3DS|Nintendo|Android|[Bb]rowsers?|GLFW|Metal|Vulkan|WebGL|WebGPU|OpenXR|Quest)\b`)

// The scene is what every backend draws, so what each of its exported names is says nothing of
// one device: a backend reads the scene its own way, and a name defined by one device is that
// device's detail leaking through a generic name. A device may still be an example further on.
func TestTheSceneDefinesNoNameByADevice(test *testing.T) {
	files := token.NewFileSet()
	packages, err := parser.ParseDir(files, ".", func(info fs.FileInfo) bool { return !strings.HasSuffix(info.Name(), "_test.go") }, parser.ParseComments)
	if err != nil {
		test.Fatal(err)
	}
	for _, parsed := range packages {
		for _, file := range parsed.Files {
			for name, summary := range exportedSummaries(file) {
				if device := devices.FindString(summary); device != "" {
					test.Errorf("%s is defined by %s: %q", name, device, summary)
				}
			}
		}
	}
}

// exportedSummaries are the first sentence of the comment of each exported name in a file: its
// types, functions, constants, variables and the exported fields of its structures.
func exportedSummaries(file *ast.File) map[string]string {
	summaries := map[string]string{}
	add := func(name string, comments ...*ast.CommentGroup) {
		for _, comment := range comments {
			if comment != nil && ast.IsExported(name) {
				summaries[name] = firstSentence(comment.Text())
				return
			}
		}
	}
	for _, declaration := range file.Decls {
		switch typed := declaration.(type) {
		case *ast.FuncDecl:
			add(typed.Name.Name, typed.Doc)
		case *ast.GenDecl:
			for _, spec := range typed.Specs {
				switch named := spec.(type) {
				case *ast.TypeSpec:
					add(named.Name.Name, named.Doc, typed.Doc)
					if structure, isStruct := named.Type.(*ast.StructType); isStruct {
						for _, field := range structure.Fields.List {
							for _, fieldName := range field.Names {
								add(named.Name.Name+"."+fieldName.Name, field.Doc, field.Comment)
							}
						}
					}
				case *ast.ValueSpec:
					for _, valueName := range named.Names {
						add(valueName.Name, named.Doc, named.Comment)
					}
				}
			}
		}
	}
	return summaries
}

// firstSentence is a comment up to its first full stop followed by a space or the end.
func firstSentence(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if end := strings.Index(text, ". "); end >= 0 {
		return text[:end+1]
	}
	return text
}

// FollowsCamera is meant for a single mesh: a node with instances is drawn as any other, so it
// counts in the bounds by its instances, and everything that asks DrawnUnderCamera agrees.
func TestANodeWithInstancesThatFollowsTheCameraIsDrawnAsAnyOther(test *testing.T) {
	instanced := &Node{Mesh: square(1), FollowsCamera: true,
		Instances: &Instances{Transforms: []graphics.Matrix{graphics.Translate(graphics.Vector{40, 0, 0, 0})}}}
	alone := &Node{Mesh: square(1), FollowsCamera: true}
	if instanced.DrawnUnderCamera() || !alone.DrawnUnderCamera() || (&Node{Mesh: square(1)}).DrawnUnderCamera() {
		test.Fatal("only a node that follows the camera without instances is drawn under it")
	}
	world := New()
	world.Nodes = []*Node{instanced, alone}
	if minimum, maximum := world.Bounds(); minimum != (graphics.Vector{40, 0, 0, 1}) || maximum != minimum {
		test.Errorf("bounds %v to %v, want the instance's origin alone", minimum, maximum)
	}
}
