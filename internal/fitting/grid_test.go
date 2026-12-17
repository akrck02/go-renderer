package fitting

import (
	"slices"
	"testing"
)

// A grid that fits is given back as it is: nothing is copied for the usual tide grid.
func TestAGridThatFitsIsKept(test *testing.T) {
	values := []float32{1, 2, 3, 4}
	shrunk, columns, rows := ShrinkGrid(values, 2, 2, 1, 4)
	if &shrunk[0] != &values[0] || columns != 2 || rows != 1 {
		test.Errorf("a 2×1 grid within 4 became %d×%d", columns, rows)
	}
}

// Each side of a grid shrinks on its own to the largest side, and each new cell averages the
// area it covers, channel by channel: four columns of two channels into two, one row kept.
func TestAGridShrinksEachSideAveragingWhatItCovers(test *testing.T) {
	values := []float32{1, 10, 3, 30, 5, 50, 7, 70}
	shrunk, columns, rows := ShrinkGrid(values, 2, 4, 1, 2)
	if want := []float32{2, 20, 6, 60}; columns != 2 || rows != 1 || !slices.Equal(shrunk, want) {
		test.Errorf("shrunk to %d×%d %v, want 2×1 %v", columns, rows, shrunk, want)
	}
}

// A grid one cell too wide and too tall shrinks by a fraction: a flat grid stays flat, and
// neither side is longer than the device takes.
func TestAGridOneCellTooLargeStaysFlat(test *testing.T) {
	const side, largest = 5, 4
	values := slices.Repeat([]float32{1, 0}, side*side)
	shrunk, columns, rows := ShrinkGrid(values, 2, side, side, largest)
	if columns != largest || rows != largest || len(shrunk) != 2*largest*largest {
		test.Fatalf("shrunk to %d×%d with %d values", columns, rows, len(shrunk))
	}
	for cell := range largest * largest {
		if difference := shrunk[2*cell] - 1; difference > 1e-6 || difference < -1e-6 || shrunk[2*cell+1] != 0 {
			test.Fatalf("cell %d is %v, %v, want 1, 0", cell, shrunk[2*cell], shrunk[2*cell+1])
		}
	}
}

// Shrinking 21 cells to 19 reads only the line's own cells: 21/19 × 19 is a hair above 21 in
// floating point, so the last new cell's area ends just past the line. A cell past it would be the
// next line's first, or past the grid.
func TestALineShrunkByAnUnevenFactorReadsOnlyItsOwnCells(test *testing.T) {
	const columns, rows, largestSide = 21, 2, 19
	values := make([]float32, columns*rows)
	for column := range columns {
		values[columns+column] = 1 // the first line is all 0, the second all 1
	}
	shrunk, shrunkColumns, _ := ShrinkGrid(values, 1, columns, rows, largestSide)
	for column := range shrunkColumns {
		if first, second := shrunk[column], shrunk[shrunkColumns+column]; first != 0 || second < 0.999 || second > 1.001 {
			test.Fatalf("new cell %d holds %v and %v, want 0 and 1, each line's own", column, first, second)
		}
	}
}
