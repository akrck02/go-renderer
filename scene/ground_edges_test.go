package scene

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// slopedSquare is a walkable square ten units a side, one unit high along z = 0 and three along
// z = 10.
func slopedSquare() *Mesh {
	return &Mesh{Positions: []float32{0, 1, 0, 10, 1, 0, 10, 3, 10, 0, 3, 10}, Indices: []uint32{0, 1, 2, 0, 2, 3}, Ground: true}
}

// The ground is found on its corners, its edges and its inner diagonal, and nowhere past them.
func TestTheGroundIsFoundOnItsEdgesAndNotPastThem(test *testing.T) {
	world := New()
	world.Nodes = []*Node{{Mesh: slopedSquare()}}
	for _, sample := range []struct {
		x, z, height float32
	}{{0, 0, 1}, {10, 10, 3}, {10, 0, 1}, {0, 10, 3}, {5, 5, 2}, {10, 5, 2}, {5, 10, 3}} {
		if height, found := world.GroundHeight(sample.x, sample.z); !found || height != sample.height {
			test.Errorf("at (%v, %v): %v, %v; want %v", sample.x, sample.z, height, found, sample.height)
		}
	}
	for _, outside := range [][2]float32{{-0.5, 5}, {11, 5}, {5, 10.5}, {5, -20}} {
		if _, found := world.GroundHeight(outside[0], outside[1]); found {
			test.Errorf("ground found at (%v, %v), outside the square", outside[0], outside[1])
		}
	}
}

// A ground deep in a tree is placed by every transform above it.
func TestAGroundDeepInATreeIsPlacedByItsAncestors(test *testing.T) {
	ground := &Node{Mesh: slopedSquare(), Transform: graphics.Translate(graphics.Vector{0, 1, 0, 0})}
	node := ground
	const depth = 20
	for range depth {
		node = &Node{Transform: graphics.Translate(graphics.Vector{1, 0, 0, 0}), Children: []*Node{node}}
	}
	world := New()
	world.Nodes = []*Node{node}
	if height, found := world.GroundHeight(depth+5, 5); !found || height != 3 {
		test.Fatalf("the ground moved %d units along x by its ancestors: %v, %v at its middle; want 3", depth, height, found)
	}
	if _, found := world.GroundHeight(5, 5); found {
		test.Fatal("the ground is still found where it was before its ancestors moved it")
	}
}

// A level of detail is used below its threshold, not at it.
func TestALevelStartsJustBelowItsScreenSize(test *testing.T) {
	mesh := &Mesh{Details: []DetailLevel{{ScreenSize: 0.5}, {ScreenSize: 0.1}}}
	for _, sample := range []struct {
		size  float32
		level int
	}{{1, 0}, {0.5, 0}, {0.4999, 1}, {0.1, 1}, {0.0999, 2}, {0, 2}} {
		if level := mesh.LevelForScreenSize(sample.size); level != sample.level {
			test.Errorf("at a screen size of %v: level %d, want %d", sample.size, level, sample.level)
		}
	}
}
