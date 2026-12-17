package water

import (
	"math"
	"strconv"
	"testing"
)

// A point that is not a number (a camera worked out from nothing) reads the grid's first cell,
// instead of an index far before the grid.
func TestTheTideAtAPointThatIsNotANumberReadsTheFirstCell(test *testing.T) {
	tide := &Tide{MaximumX: 2, MaximumZ: 1, Columns: 2, Rows: 1, InPhase: []float32{1, 3}, InQuadrature: []float32{0, 0}}
	notANumber := float32(math.NaN())
	if offset := tide.OffsetAt(notANumber, notANumber, 0); offset != 1 {
		test.Errorf("the offset at NaN is %v, want the first cell's 1", offset)
	}
}

// A grid whose columns times rows pass an int is flat, not read past its heights: the product
// wrapped to a small number its heights matched.
func TestATideWiderThanAnIntCountsIsFlat(test *testing.T) {
	const side = 1<<16 + 1 // side × side is 4,295,098,369: 131,073 once wrapped in 32 bits
	grid := make([]float32, 1<<17+1)
	tide := &Tide{MaximumX: 10, MaximumZ: 10, Columns: side, Rows: side, InPhase: grid, InQuadrature: grid}
	if _, readable := tide.Cells(); readable {
		test.Error("the grid reads as readable")
	}
	if offset := tide.OffsetAt(5, 5, 0); offset != 0 {
		test.Errorf("the offset is %v, want a flat 0", offset)
	}
}

// The tide follows its harmonic: at a cell's centre the grid's value, between cells a blend, and
// outside the area the nearest edge's, which half a turn inverts.
func TestTheTideFollowsItsHarmonic(test *testing.T) {
	tide := &Tide{MinimumX: 0, MinimumZ: 0, MaximumX: 2, MaximumZ: 1, Columns: 2, Rows: 1,
		InPhase: []float32{1, 3}, InQuadrature: []float32{0, 0}}
	cases := []struct {
		name         string
		x, angle     float32
		wantedOffset float32
	}{
		{"at the first cell's centre", 0.5, 0, 1},
		{"between the cells", 1, 0, 2},
		{"outside the area, half a turn on", -50, math.Pi, -1},
	}
	for _, each := range cases {
		if offset := tide.OffsetAt(each.x, 0.5, each.angle); math.Abs(float64(offset-each.wantedOffset)) > 1e-5 {
			test.Errorf("%s: the offset is %v, want %v", each.name, offset, each.wantedOffset)
		}
	}
}

// A grid more than 2^24 cells wide is read to its last cell, and not past it: in float32 the last
// cell's number can round up to one past the grid.
func TestATideWiderThanFloat32sWholeNumbersReadsItsLastCell(test *testing.T) {
	const columns = 1<<24 + 4 // the last cell, 2^24 + 3, rounds up to 2^24 + 4 in float32
	grid := make([]float32, columns)
	grid[columns-1] = 7
	tide := &Tide{MaximumX: 1, MaximumZ: 1, Columns: columns, Rows: 1, InPhase: grid, InQuadrature: grid}
	if offset := tide.OffsetAt(1, 0.5, 0); offset != 7 {
		test.Errorf("the offset at the far edge is %v, want the last cell's 7", offset)
	}
}

// Cells counts a tide's cells only when both grids hold that many heights over an area of some
// width and depth: the processor's OffsetAt and the GPU's data texture read the same grids, or
// leave the sea still alike.
func TestATidesCellsAreCountedOnlyWhenItsGridsHoldThem(test *testing.T) {
	four := []float32{1, 2, 3, 4}
	cases := []struct {
		name     string
		tide     Tide
		cells    int
		readable bool
	}{
		{"two by two", Tide{MaximumX: 1, MaximumZ: 1, Columns: 2, Rows: 2, InPhase: four, InQuadrature: four}, 4, true},
		{"an area of no width", Tide{MinimumX: 1, MaximumX: 1, MaximumZ: 1, Columns: 2, Rows: 2, InPhase: four, InQuadrature: four}, 0, false},
		{"an area of no depth", Tide{MaximumX: 1, MaximumZ: -1, Columns: 2, Rows: 2, InPhase: four, InQuadrature: four}, 0, false},
		{"no columns", Tide{MaximumX: 1, MaximumZ: 1, Rows: 2, InPhase: four, InQuadrature: four}, 0, false},
		{"sides below zero", Tide{MaximumX: 1, MaximumZ: 1, Columns: -2, Rows: -2, InPhase: four, InQuadrature: four}, 0, false},
		{"a short grid", Tide{MaximumX: 1, MaximumZ: 1, Columns: 2, Rows: 2, InPhase: four, InQuadrature: four[:3]}, 0, false},
		{"sides past an int", Tide{MaximumX: 1, MaximumZ: 1, Columns: 1<<16 + 1, Rows: 1<<16 + 1, InPhase: four, InQuadrature: four}, 0, false},
		{"sides whose product wraps 64 bits", Tide{MaximumX: 1, MaximumZ: 1, Columns: sideThatWraps64, Rows: sideThatWraps64, InPhase: four, InQuadrature: four}, 0, false},
	}
	for _, each := range cases {
		if cells, readable := each.tide.Cells(); cells != each.cells || readable != each.readable {
			test.Errorf("%s: %d cells (%v), want %d (%v)", each.name, cells, readable, each.cells, each.readable)
		}
	}
}

// sideThatWraps64 is 2^32 where int has 64 bits, and 2^16 where it has 32: the product of two
// wraps an int to 0 cells. A variable, as the constant 2^32 does not compile for 32 bits.
var sideThatWraps64 = 1 << (strconv.IntSize / 2)
