package scene

import (
	"math"
	"strconv"
	"testing"
)

func TestLevelVariationFollowsTheHarmonic(test *testing.T) {
	variation := &LevelVariation{MinimumX: 0, MinimumZ: 0, MaximumX: 2, MaximumZ: 1, Columns: 2, Rows: 1,
		InPhase: []float32{1, 3}, InQuadrature: []float32{0, 0}}
	water := &Water{Level: 10, Variation: variation}
	if level := water.LevelAt(0.5, 0.5); math.Abs(float64(level-11)) > 1e-5 {
		test.Fatalf("at the first cell centre with angle 0 the level should be 11, got %v", level)
	}
	if level := water.LevelAt(1, 0.5); math.Abs(float64(level-12)) > 1e-5 {
		test.Fatalf("between the cells the offset should be interpolated, got %v", level)
	}
	variation.Angle = math.Pi
	if level := water.LevelAt(-50, 0.5); math.Abs(float64(level-9)) > 1e-5 {
		test.Fatalf("outside the area the edge applies, and half a turn inverts it: got %v", level)
	}
}

// A point that is not a number (a camera worked out from nothing) reads the grid's first cell:
// converted to an int as it was, NaN became the smallest int on x86 and indexed far before the
// grid.
func TestTheWaterAtAPointThatIsNotANumberReadsTheFirstCell(test *testing.T) {
	variation := &LevelVariation{MaximumX: 2, MaximumZ: 1, Columns: 2, Rows: 1, InPhase: []float32{1, 3}, InQuadrature: []float32{0, 0}}
	notANumber := float32(math.NaN())
	if offset := variation.OffsetAt(notANumber, notANumber); offset != 1 {
		test.Errorf("the offset at NaN is %v, want the first cell's 1", offset)
	}
}

// A grid more than 2^24 cells wide is read to its last cell, and not past it: in float32 the last
// cell's number can round up to one past the grid.
func TestTheWaterOfAGridPastFloat32sWholeNumbersReadsItsLastCell(test *testing.T) {
	const columns = 1<<24 + 4 // the last cell, 2^24 + 3, rounds up to 2^24 + 4 in float32
	grid := make([]float32, columns)
	grid[columns-1] = 7
	variation := &LevelVariation{MaximumX: 1, MaximumZ: 1, Columns: columns, Rows: 1, InPhase: grid, InQuadrature: grid}
	if offset := variation.OffsetAt(1, 0.5); offset != 7 {
		test.Errorf("the offset at the far edge is %v, want the last cell's 7", offset)
	}
}

// A grid whose columns times rows pass a 32-bit int reads as flat, not past its heights: the
// product wrapped to a small number its heights matched.
func TestTheWaterOfAGridWiderThanAnIntCountsIsFlat(test *testing.T) {
	const side = 1<<16 + 1 // side × side is 4,295,098,369: 131,073 once wrapped in 32 bits
	grid := make([]float32, 1<<17+1)
	variation := &LevelVariation{MaximumX: 10, MaximumZ: 10, Columns: side, Rows: side, InPhase: grid, InQuadrature: grid}
	if offset := variation.OffsetAt(5, 5); offset != 0 {
		test.Errorf("the offset is %v, want a flat 0", offset)
	}
}

// Cells counts a variation's cells only when both grids hold that many heights: the CPU's
// OffsetAt and the GPU's texture read the same grids, or leave the water flat alike.
func TestAVariationsCellsAreCountedOnlyWhenItsGridsHoldThem(test *testing.T) {
	four := []float32{1, 2, 3, 4}
	cases := []struct {
		name      string
		variation LevelVariation
		cells     int
		readable  bool
	}{
		{"two by two", LevelVariation{Columns: 2, Rows: 2, InPhase: four, InQuadrature: four}, 4, true},
		{"no columns", LevelVariation{Rows: 2, InPhase: four, InQuadrature: four}, 0, false},
		{"sides below zero", LevelVariation{Columns: -2, Rows: -2, InPhase: four, InQuadrature: four}, 0, false},
		{"a short grid", LevelVariation{Columns: 2, Rows: 2, InPhase: four, InQuadrature: four[:3]}, 0, false},
		{"sides past an int", LevelVariation{Columns: 1<<16 + 1, Rows: 1<<16 + 1, InPhase: four, InQuadrature: four}, 0, false},
	}
	for _, each := range cases {
		if cells, readable := each.variation.Cells(); cells != each.cells || readable != each.readable {
			test.Errorf("%s: %d cells (%v), want %d (%v)", each.name, cells, readable, each.cells, each.readable)
		}
	}
}

// sideThatWraps64 is 2^32 where int has 64 bits, and 2^16 where it has 32: the product of two
// wraps an int to 0 cells. A variable, as the constant 2^32 does not compile for 32 bits.
var sideThatWraps64 = 1 << (strconv.IntSize / 2)

// Two sides of 2^32 make 2^64 cells, which an int64 holds as 0: Cells must not call such a grid
// readable, or OffsetAt reads cells its grids of one height do not have and panics, and the GPU is
// handed an empty texture for one of 2^64 texels.
func TestAGridWhoseCellsWrap64BitsIsNotReadable(test *testing.T) {
	variation := &LevelVariation{MaximumX: 10, MaximumZ: 10, Columns: sideThatWraps64, Rows: sideThatWraps64,
		InPhase: []float32{1}, InQuadrature: []float32{1}}
	if cells, readable := variation.Cells(); readable {
		test.Errorf("Cells says %d cells, readable, for %d × %d", cells, variation.Columns, variation.Rows)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("OffsetAt panicked: %v", recovered)
		}
	}()
	variation.OffsetAt(5, 5)
}
