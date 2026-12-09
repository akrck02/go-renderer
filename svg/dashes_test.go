package svg

import (
	"strings"
	"testing"
)

// A dashed stroke paints its dashes and leaves its gaps, from where its offset says.
func TestADashedStrokePaintsItsDashesAndLeavesItsGaps(test *testing.T) {
	dashed := stroked("M0 5 H10", `stroke-dasharray="2 2"`) // dashes from 0 to 2, 4 to 6, 8 to 10
	for x, want := range map[int]float64{1: 1, 2: 0, 3: 0, 5: 1, 9: 1} {
		if got := opacityAt(test, dashed, 10, 10, x, 5); got < want-0.01 || got > want+0.01 {
			test.Errorf("pixel %d of the dashed line covers %.2f, want %.0f", x, got, want)
		}
	}
	shifted := stroked("M0 5 H10", `stroke-dasharray="2 2" stroke-dashoffset="2"`) // a gap first
	if got := opacityAt(test, shifted, 10, 10, 1, 5); got > 0.01 {
		test.Errorf("with an offset of a dash, the line starts painted: %.2f", got)
	}
}

// longDashedLines is how many lines the dashed path of the test below draws, each a thousand
// million units long, far past the picture.
const longDashedLines = 2_000

// Hunter q, round 275: maximumDashes cut each run of a path into 4,096 dashes at the most, but
// counted them run by run, so a path of many short moves, each to a line far past the picture,
// was cut into 4,096 dashes a line, and stroked with a polygon for each. A document of 20 KB,
// 2,000 such lines in one path, asked for 8 million dashes in one outline: gigabytes, and minutes
// to fill. Every cut is now taken from the picture's one allowance, mostAddedPoints.
func TestManyLongDashedLinesAreDrawnWithinBoundedMemory(test *testing.T) {
	readsAndDrawsInAChild(test, stroked(strings.Repeat("M0 5H1e9", longDashedLines), `stroke-dasharray="1"`))
}
