package scene

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// Hunter q, round 120: b72 sizes the ground's cells by the median triangle, and puts a
// triangle covering more than mostCellsATriangle cells aside, counting its cells as an int. On a
// 32-bit target (the 3DS through TinyGo, where go-3ds's explorer asks GroundHeight; GOARCH=386
// here) an int holds up to 2^31 - 1. Run with GOARCH=386 to see it: on 64 bits it passes.

// islandOverSeaFloor is two walkable triangles a metre wide by the corner, over a sea floor of one
// triangle 65,536 by 32,769 metres: the floor covers 65,537 × 32,770 cells of a metre, more than
// a 32-bit int counts.
func islandOverSeaFloor() *Scene {
	island := &Mesh{Ground: true, Positions: []float32{0, 1, 0, 1, 1, 0, 0, 1, 1, 1, 1, 1, 2, 1, 1, 1, 1, 2},
		Indices: []uint32{0, 2, 1, 3, 5, 4}}
	floor := &Mesh{Ground: true, Positions: []float32{0, -5, 0, 65536, -5, 0, 0, -5, 32769}, Indices: []uint32{0, 2, 1}}
	world := New()
	world.Nodes = []*Node{{Transform: graphics.Identity(), Mesh: island}, {Transform: graphics.Identity(), Mesh: floor}}
	return world
}

// A sea floor wide in cells under a small island is ground, on 32 bits as on 64: its cells
// counted past an int's range wrapped to a number below zero, which passed for "few cells", and
// making the list of them panicked (makeslice: cap out of range).
func TestASeaFloorOfManyCellsIsGroundOn32Bits(test *testing.T) {
	test.Skip("hunter: on a 32-bit int (the 3DS), countCellsTouched multiplies a large triangle's columns by its rows past 2^31, the product wraps below zero, passes for at most 16 cells, and make panics with a capacity below zero: GroundHeight crashes over an island with a wide sea floor (severity 3, regression dc5365e)")
	world := islandOverSeaFloor()
	if height, found := world.GroundHeight(30000, 10000); !found || height != -5 {
		test.Errorf("the sea floor is at %v, %v, want -5", height, found)
	}
}
