package svg

import (
	"math"
	"testing"
)

func TestAnArcBecomesCurvesThroughItsEnds(test *testing.T) {
	// half a circle of radius 5 around (5,0), from (0,0) to (10,0), flags written together
	steps, err := readPathData("M0 0 A5 5 0 0110 0")
	if err != nil {
		test.Fatal(err)
	}
	if len(steps) < 3 || !near(steps[len(steps)-1].end(), point{10, 0}) {
		test.Fatalf("the arc reads into %v, want curves ending at (10,0)", ends(steps))
	}
	for _, step := range steps[1:] {
		end := step.end()
		if step.kind != curveStep || math.Abs(math.Hypot(end.x-5, end.y)-5) > 1e-6 {
			test.Errorf("a piece of the arc ends at %v, off its circle", end)
		}
	}
	// sweep 1 turns the positive way, clockwise as the screen shows it, since y grows down: from
	// the left end it goes up, over the top
	if middle := steps[1].end(); middle.y > 0 {
		test.Errorf("the arc goes through %v, on the side its sweep does not say", middle)
	}
}

// An arc too small to reach its end is scaled up, as SVG says, and one with no radius is a line.
func TestAnArcOutOfReachIsScaledAndOneWithoutRadiusIsALine(test *testing.T) {
	steps, err := readPathData("M0 0 A1 1 0 0 1 10 0")
	if err != nil || !near(steps[len(steps)-1].end(), point{10, 0}) {
		test.Errorf("the small arc reads into %v, %v", ends(steps), err)
	}
	steps, _ = readPathData("M0 0 A0 5 0 0 1 10 0")
	if len(steps) != 2 || steps[1].kind != lineStep {
		test.Errorf("the arc without radius reads into %v, want a line", steps)
	}
}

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

// largestFuzzedArcPieces is the most cubic curves an arc is drawn with: a whole turn in quarters.
const largestFuzzedArcPieces = 4

// largestFuzzedArcNumber is the largest coordinate or radius a fuzzed arc has: far past any
// drawing's, yet where the sum of two ends is still a number, so a point past float64's range is
// the arc's doing and not its ends'.
const largestFuzzedArcNumber = 1e100

// withinFuzzedRange tells whether every value is a number no larger than largestFuzzedArcNumber.
func withinFuzzedRange(values ...float64) bool {
	for _, value := range values {
		if !(math.Abs(value) <= largestFuzzedArcNumber) { // NaN fails every comparison
			return false
		}
	}
	return true
}

// FuzzAnArcEndsWhereThePathSays draws any arc, as a stranger's path may name any radii, turn and
// flags: it is a line or up to four cubic curves whose points are all numbers, and it ends
// exactly where the path says, so the path's next command starts there.
func FuzzAnArcEndsWhereThePathSays(f *testing.F) {
	f.Add(0.0, 0.0, 10.0, 0.0, 5.0, 5.0, 0.0, false, true)
	f.Add(2.0, 2.0, 14.0, 14.0, 6.0, 3.0, 30.0, true, false)
	f.Add(0.0, 0.0, 1e-300, 1e99, 1e-300, 1e99, 45.0, true, true)
	f.Fuzz(func(test *testing.T, fromX, fromY, toX, toY, radiusX, radiusY, turnDegrees float64, large, sweep bool) {
		if !withinFuzzedRange(fromX, fromY, toX, toY, radiusX, radiusY) || !isFinite(turnDegrees) {
			return
		}
		from, to := point{fromX, fromY}, point{toX, toY}
		steps := arcSteps(from, to, ellipse{radiusX, radiusY, turnDegrees}, large, sweep)
		if from == to {
			if len(steps) != 0 {
				test.Fatalf("an arc to where it starts draws %d steps", len(steps))
			}
			return
		}
		if len(steps) == 0 || len(steps) > largestFuzzedArcPieces {
			test.Fatalf("an arc from %v to %v is %d steps", from, to, len(steps))
		}
		if end := steps[len(steps)-1].end(); end != to {
			test.Fatalf("an arc from %v to %v ends at %v", from, to, end)
		}
		for _, piece := range steps {
			if piece.kind != curveStep && (piece.kind != lineStep || len(steps) != 1) {
				test.Fatalf("an arc holds a step of kind %d", piece.kind)
			}
			for _, at := range piece.points {
				if !isFinite(at.x, at.y) {
					test.Fatalf("an arc from %v to %v (%v, %v, %v) has a point that is no number: %v", from, to, radiusX, radiusY, turnDegrees, steps)
				}
			}
		}
	})
}
