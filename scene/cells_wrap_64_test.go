package scene

import (
	"strconv"
	"testing"
)

// Hunter q, round 129: LevelVariation.Cells (b77, fc285f3), which multiplies the sides in 64 bits.

// A side of 2^32: the product of two wraps an int64 to 0 cells.
const sideThatWraps64 = 1 << 32

// Two sides of 2^32 make 2^64 cells, which an int64 holds as 0: Cells must not call such a grid
// readable, or OffsetAt reads cells its grids of one height do not have and panics, and the GPU is
// handed an empty texture for one of 2^64 texels.
func TestAGridWhoseCellsWrap64BitsIsNotReadable(test *testing.T) {
	test.Skip("hunter: Cells multiplies the sides in int64, which two sides of 2^32 wrap to 0 cells, so the grid reads as readable and OffsetAt panics (severity 1, pre-existing)")
	if strconv.IntSize != 64 {
		test.Skip("a side of 2^32 needs a 64-bit int")
	}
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
