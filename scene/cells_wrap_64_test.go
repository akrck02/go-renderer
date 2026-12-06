package scene

import (
	"strconv"
	"testing"
)

// Hunter q, round 129: LevelVariation.Cells (b77, fc285f3), which multiplies the sides in 64 bits.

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
