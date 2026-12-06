package scene

import (
	"fmt"
	"math"
	"testing"
)

// Hunter q, round 108: walkable meshes with corners no surface has (not a number, infinite),
// beside good ground. A program that builds its ground (a terrain from noise, a height divided
// by a distance of zero) can make such a corner; the rest of its ground must still be found.

// goodGround is a walkable triangle at height 1 over the square from (0, 0) to (10, 10).
func goodGround() *Node {
	return &Node{Mesh: &Mesh{Ground: true, Positions: []float32{0, 1, 0, 10, 1, 0, 0, 1, 10}}}
}

// groundHeightBeside asks the height at (1, 1) of a scene with the good ground and a walkable mesh
// of these positions, and tells what it panicked with, if it did.
func groundHeightBeside(positions []float32) (height float32, found bool, panicked string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			panicked = fmt.Sprint(recovered)
		}
	}()
	world := New()
	world.Nodes = []*Node{{Mesh: &Mesh{Ground: true, Positions: positions}}, goodGround()}
	height, found = world.GroundHeight(1, 1)
	return height, found, ""
}

// A triangle with a corner that is not a number, or with every corner so, or with heights that
// are not, is left out, and an empty mesh or a triangle of one point adds nothing: the good
// ground beside them is found as it would be alone.
func TestOddMeshesBesideTheGroundDoNotHideIt(test *testing.T) {
	notANumber := float32(math.NaN())
	for name, positions := range map[string][]float32{
		"empty":                 nil,
		"one point":             {1, 5, 1, 1, 5, 1, 1, 5, 1},
		"a corner not a number": {notANumber, 5, 0, 10, 5, 0, 0, 5, 10},
		"no corner a number":    {notANumber, 5, notANumber, notANumber, 5, notANumber, notANumber, 5, notANumber},
		"heights not a number":  {0, notANumber, 0, 10, notANumber, 0, 0, notANumber, 10},
	} {
		height, found, panicked := groundHeightBeside(positions)
		if panicked != "" || !found || height != 1 {
			test.Errorf("beside a mesh with %s the ground is at %v (found: %v, panicked: %q), want 1", name, height, found, panicked)
		}
	}
}

// An infinite corner is as odd as one that is not a number: it must not make asking for the
// ground panic, and the good ground beside it is still found.
func TestAnInfiniteCornerDoesNotHideTheGround(test *testing.T) {
	infinity := float32(math.Inf(1))
	height, found, panicked := groundHeightBeside([]float32{infinity, 5, 0, 10, 5, 0, 0, 5, 10})
	if panicked != "" || !found || height != 1 {
		test.Errorf("beside an infinite corner the ground is at %v (found: %v, panicked: %q), want 1", height, found, panicked)
	}
}

// A walkable triangle with an index past its mesh's positions (a mesh a program built, or one a
// loader let through) is left out, and the good ground beside it is still found: reading the
// corner it names panicked.
func TestAnIndexPastTheVerticesDoesNotHideTheGround(test *testing.T) {
	stray := &Node{Mesh: &Mesh{Ground: true, Positions: []float32{0, 5, 0, 10, 5, 0, 0, 5, 10}, Indices: []uint32{0, 1, 7}}}
	world := New()
	world.Nodes = []*Node{stray, goodGround()}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("GroundHeight panicked: %v", recovered)
		}
	}()
	if height, found := world.GroundHeight(1, 1); !found || height != 1 {
		test.Errorf("beside a stray index the ground is at %v (found: %v), want 1", height, found)
	}
}
