package svg

import "testing"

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
