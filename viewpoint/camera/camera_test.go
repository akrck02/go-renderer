package camera

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

// moduleRoot is the folder of go.mod, seen from this package's folder.
const moduleRoot = "../.."

// usesOfController counts the places in the module's code, tests left out, that name the
// Controller contract: as camera.Controller from another package, or as Controller inside this
// one, its own declaration left out. declared tells whether camera declares it at all.
func usesOfController(test *testing.T) (uses int, declared bool) {
	test.Helper()
	files := token.NewFileSet()
	err := filepath.WalkDir(moduleRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == "testdata" || strings.HasPrefix(entry.Name(), ".")) && path != moduleRoot {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil // a file for another platform's tags may not parse here; it names nothing we count
		}
		inCamera := parsed.Name.Name == "camera" && filepath.Dir(path) == filepath.Join(moduleRoot, "viewpoint", "camera")
		fileUses, fileDeclares := controllerNames(parsed, inCamera)
		uses += fileUses
		declared = declared || fileDeclares
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return uses, declared
}

// controllerNames counts the names of the Controller contract in one parsed file: camera.Controller
// anywhere, and Controller alone inside the camera package, whose declaration it reports instead.
func controllerNames(parsed *ast.File, inCamera bool) (uses int, declared bool) {
	ast.Inspect(parsed, func(node ast.Node) bool {
		switch named := node.(type) {
		case *ast.TypeSpec:
			if inCamera && named.Name.Name == "Controller" {
				declared = true
				return false // the declaration itself is no use
			}
		case *ast.SelectorExpr:
			if prefix, isName := named.X.(*ast.Ident); isName && prefix.Name == "camera" && named.Sel.Name == "Controller" {
				uses++
			}
		case *ast.Ident:
			if inCamera && named.Name == "Controller" {
				uses++
			}
		}
		return true
	})
	return uses, declared
}

// A contract is for its callers: a function or a field that takes any controller. Orbit, Walk and
// Map each move a camera, but nothing in the renderer (nor in the stack's programs, searched)
// took a Controller: the viewer moves each with its own near plane, so one caller would have been
// forced. The interface went; if it comes back, it comes back with what takes it.
func TestACameraControllerContractIsDeclaredOnlyWithACaller(test *testing.T) {
	if uses, declared := usesOfController(test); declared && uses == 0 {
		test.Error("nothing takes a camera.Controller: the contract has no caller")
	}
}

// controller is what Orbit, Map and Walk share.
type controller interface {
	Update(state *input.State, seconds float64, camera *viewpoint.Lens)
}

// afterHolding updates a controller once with some keys held, from a fresh state.
func afterHolding(controller interface {
	Update(*input.State, float64, *viewpoint.Lens)
}, keys ...input.Key) {
	state := input.NewState()
	for _, key := range keys {
		state.Feed().SetKey(key, true)
	}
	var seen viewpoint.Lens
	controller.Update(state, 0.1, &seen)
}

// same tells whether two numbers are equal but for rounding.
func same(first, second float64) bool { return math.Abs(first-second) < 1e-9 }

func near(first, second float32) bool { return math.Abs(float64(first-second)) < 1e-4 }

func flatGround(height float32) GroundFunc {
	return func(x, z float32) (float32, bool) { return height, true }
}

// slope is ground that rises one unit for each unit of x, and is missing west of x = 0.
func slope(x, z float32) (float32, bool) { return x, x >= 0 }

func TestTheOrbitAndTheMapKeepTheirTargetInsideItsLimitsAndOnTheGround(test *testing.T) {
	limits := [4]float32{0, 10, -5, 5}
	cases := []struct {
		target, want graphics.Vector
	}{
		{graphics.Vector{20, 0, 9, 1}, graphics.Vector{10, 20, 5, 1}}, // pulled back inside, on the doubled ground
		{graphics.Vector{4, 7, -1, 1}, graphics.Vector{4, 8, -1, 1}},  // inside: only lifted to the ground
		{graphics.Vector{-3, 7, -9, 1}, graphics.Vector{0, 0, -5, 1}}, // pulled back to the edge, where the ground is 0
	}
	for _, each := range cases {
		orbit := NewOrbit(each.target, 10)
		orbit.TargetLimits, orbit.Ground, orbit.VerticalScale = limits, slope, 2
		view := NewMap(each.target, 10)
		view.TargetLimits, view.Ground, view.VerticalScale = limits, slope, 2
		var seen viewpoint.Lens
		orbit.Update(nil, 0, &seen)
		view.Update(nil, 0, &seen)
		if orbit.Target != each.want || view.Target != each.want {
			test.Errorf("target %v: orbit %v, map %v, want %v", each.target, orbit.Target, view.Target, each.want)
		}
	}
}

func TestAControllerWithoutLimitsOrGroundLeavesItsTargetWhereItIs(test *testing.T) {
	target := graphics.Vector{-30, -4, 50, 1}
	orbit, view := NewOrbit(target, 10), NewMap(target, 10)
	var seen viewpoint.Lens
	orbit.Update(nil, 0, &seen)
	view.Update(nil, 0, &seen)
	if orbit.Target != target || view.Target != target {
		test.Errorf("orbit %v, map %v, want %v untouched", orbit.Target, view.Target, target)
	}
}

func TestTheTargetStaysWhereTheGroundIsMissing(test *testing.T) {
	missing := func(x, z float32) (float32, bool) { return 99, false }
	got := targetOnGround(graphics.Vector{1, 6, 2, 1}, [4]float32{}, missing, 1)
	if got != (graphics.Vector{1, 6, 2, 1}) {
		test.Errorf("target %v, want its height kept where there is no ground", got)
	}
}

func TestNoGroundFunctionFindsNoGroundAndAZeroScaleIsOne(test *testing.T) {
	var none GroundFunc
	if _, found := none.scaledHeight(0, 0, 2); found {
		test.Fatal("a nil ground found ground")
	}
	if height, found := flatGround(5).scaledHeight(0, 0, 0); !found || height != 5 {
		test.Fatalf("got %v, %v; want 5 with a vertical scale of 0", height, found)
	}
}

func TestTheArrowsTurnTheOrbitAndTheWalkerAtTheSameSpeed(test *testing.T) {
	const seconds = 0.5
	state := input.NewState()
	state.Feed().SetKey(input.KeyRight, true)
	var lens viewpoint.Lens
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	walk := NewWalk(0, 0, 2, 1)
	orbitBefore, walkBefore := orbit.Yaw, walk.Yaw
	orbit.Update(state, seconds, &lens)
	walk.Update(state, seconds, &lens)
	orbitTurn, walkTurn := math.Abs(orbit.Yaw-orbitBefore), math.Abs(walk.Yaw-walkBefore)
	if math.Abs(orbitTurn-0.8) > 1e-9 || math.Abs(walkTurn-0.8) > 1e-9 {
		test.Fatalf("half a second of the right arrow turns the orbit %v and the walker %v; want 0.8 each", orbitTurn, walkTurn)
	}
}

// heldInput is a step where a person does everything at once: a key held, both sticks pushed, a
// drag and a scroll, so every controller has something to do.
func heldInput() *input.State {
	state := input.NewState()
	state.WindowWidth, state.WindowHeight = 800, 600
	feed := state.Feed()
	feed.SetKey(input.KeyW, true)
	feed.SetKey(input.KeyLeft, true)
	feed.SetStick(0.5, 0.5)
	feed.SetRightStick(0.3, 0)
	feed.SetButton(input.MouseLeft, true)
	feed.MoveCursor(10, 10)
	feed.AddScroll(1)
	return state
}

// Every controller moves the camera at every frame, so moving it allocates nothing: a frame that
// makes garbage makes the collector pause the game now and then.
func TestMovingACameraAllocatesNothing(test *testing.T) {
	state, lens, head, rig := heldInput(), viewpoint.Lens{}, graphics.Pose{Orientation: graphics.Quaternion{W: 1}}, viewpoint.Rig{}
	orbit, view := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100), NewMap(graphics.Vector{0, 0, 0, 1}, 100)
	walk, rigWalk := NewWalk(0, 0, 1.7, 3), &RigWalk{Ground: flatGround(0)}
	walk.Ground = flatGround(0)
	for name, move := range map[string]func(){
		"the orbit":            func() { orbit.Update(state, 1.0/60, &lens) },
		"the orbit's gesture":  func() { orbit.Gesture(input.Gesture{Spread: 1.01, Turn: 0.01, CenterX: 400, CenterY: 300}, 800, 600) },
		"the walker":           func() { walk.Update(state, 1.0/60, &lens) },
		"the map":              func() { view.Update(state, 1.0/60, &lens) },
		"the headset's walker": func() { rigWalk.Update(state, 1.0/60, head, &rig) },
	} {
		if allocations := testing.AllocsPerRun(100, move); allocations != 0 {
			test.Errorf("moving %s allocates %v times a frame", name, allocations)
		}
	}
}
