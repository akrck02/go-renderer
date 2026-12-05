package svg

import (
	"math"
	"testing"
)

func TestAnArcsFlagsChooseWhichWayRoundItGoes(test *testing.T) {
	cases := []struct {
		name, path string
		x, y       int
		want       float64
	}{
		// a half circle from the left edge to the right: clockwise on screen goes over the top
		{"sweep 1 fills the top", "M0 12 A12 12 0 0 1 24 12 Z", 12, 4, 1},
		{"sweep 1 leaves the bottom", "M0 12 A12 12 0 0 1 24 12 Z", 12, 20, 0},
		{"sweep 0 fills the bottom", "M0 12 A12 12 0 0 0 24 12 Z", 12, 20, 1},
		// three quarters of a circle from the top to the left, round by the right and the bottom
		{"the large arc fills the far quarter", "M12 0 A12 12 0 1 1 0 12 L12 12 Z", 17, 17, 1},
		{"the large arc leaves the near quarter", "M12 0 A12 12 0 1 1 0 12 L12 12 Z", 6, 6, 0},
		// and the other way round, from the top to the right by the left and the bottom
		{"the large arc against the clock fills the far quarter", "M12 0 A12 12 0 1 0 24 12 L12 12 Z", 6, 17, 1},
		{"the large arc against the clock leaves the near quarter", "M12 0 A12 12 0 1 0 24 12 L12 12 Z", 17, 6, 0},
		{"radii too small grow to reach", "M0 12 A1 1 0 0 1 24 12 Z", 12, 4, 1},
	}
	for _, each := range cases {
		source := `<svg viewBox="0 0 24 24"><path d="` + each.path + `"/></svg>`
		if got := opacityAt(test, source, 24, 24, each.x, each.y); math.Abs(got-each.want) > 0.25 {
			test.Errorf("%s: pixel (%d, %d) is %.2f covered, want %.0f", each.name, each.x, each.y, got, each.want)
		}
	}
}
