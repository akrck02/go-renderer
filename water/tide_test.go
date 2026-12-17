package water

import (
	"math"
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
