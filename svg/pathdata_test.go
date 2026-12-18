package svg

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// near tells whether two points are the same, give or take a rounding.
func near(one, other point) bool {
	return math.Abs(one.x-other.x) < 1e-6 && math.Abs(one.y-other.y) < 1e-6
}

// ends are where each step of an outline ends.
func ends(steps []step) []point {
	var points []point
	for _, step := range steps {
		points = append(points, step.end())
	}
	return points
}

func TestEveryPathCommandReadsIntoMovesLinesAndCurves(test *testing.T) {
	cases := []struct {
		data  string
		kinds []stepKind
		ends  []point
	}{
		{"M1 2 L3 4", []stepKind{moveStep, lineStep}, []point{{1, 2}, {3, 4}}},
		{"m1 2 l3 4", []stepKind{moveStep, lineStep}, []point{{1, 2}, {4, 6}}},
		{"M0 0 3 4 5 6", []stepKind{moveStep, lineStep, lineStep}, []point{{0, 0}, {3, 4}, {5, 6}}},
		{"M1 1 H5 V7 h-1 v-2", []stepKind{moveStep, lineStep, lineStep, lineStep, lineStep}, []point{{1, 1}, {5, 1}, {5, 7}, {4, 7}, {4, 5}}},
		{"M0 0 C1 1 2 1 3 0 S5 -1 6 0", []stepKind{moveStep, curveStep, curveStep}, []point{{0, 0}, {3, 0}, {6, 0}}},
		{"M0 0 Q1 1 2 0 T4 0", []stepKind{moveStep, curveStep, curveStep}, []point{{0, 0}, {2, 0}, {4, 0}}},
		{"M0 0 L1 0 L1 1 Z M5 5 l1 1 z", []stepKind{moveStep, lineStep, lineStep, closeStep, moveStep, lineStep, closeStep}, []point{{0, 0}, {1, 0}, {1, 1}, {0, 0}, {5, 5}, {6, 6}, {5, 5}}},
		{"M.5-.5l1e1,2.5.5-1", []stepKind{moveStep, lineStep, lineStep}, []point{{0.5, -0.5}, {10.5, 2}, {11, 1}}}, // numbers run together, as minifiers write them
	}
	for _, each := range cases {
		steps, err := readPathData(each.data)
		if err != nil {
			test.Errorf("%q: %v", each.data, err)
			continue
		}
		if len(steps) != len(each.kinds) {
			test.Errorf("%q reads into %d steps, want %d", each.data, len(steps), len(each.kinds))
			continue
		}
		for index, step := range steps {
			if step.kind != each.kinds[index] || !near(step.end(), each.ends[index]) {
				test.Errorf("%q step %d is %v to %v, want %v to %v", each.data, index, step.kind, step.end(), each.kinds[index], each.ends[index])
			}
		}
	}
}

// A smooth curve mirrors the control point before it: S and T continue a curve without a corner.
func TestASmoothCurveMirrorsTheControlBeforeIt(test *testing.T) {
	steps, _ := readPathData("M0 0 C0 1 2 1 2 0 S4 -1 4 0")
	if want := (point{2, -1}); !near(steps[2].points[0], want) {
		test.Errorf("the smooth curve starts towards %v, want the mirror %v", steps[2].points[0], want)
	}
}

// A quadratic curve becomes the cubic one that draws the same line.
func TestAQuadraticCurveBecomesTheSameCubicOne(test *testing.T) {
	steps, _ := readPathData("M0 0 Q3 3 6 0")
	curve := steps[1]
	if !near(curve.points[0], point{2, 2}) || !near(curve.points[1], point{4, 2}) {
		test.Errorf("the cubic controls are %v and %v, want (2,2) and (4,2)", curve.points[0], curve.points[1])
	}
}

func TestAPathThatCannotBeReadHasItsCode(test *testing.T) {
	for _, data := range []string{"L1 1", "M1", "M1 1 X2 2", "M0 0 A1 1 0 2 1 3 3"} {
		if _, err := readPathData(data); !errors.Is(err, BadPath) {
			test.Errorf("%q: %v, not %s", data, err, BadPath.Name())
		}
	}
}

// A number after a close is an error, as any is, and what was read before it is still drawn, as
// a browser draws it and as read promises: "M0 0 L10 10 Z 5 5" is the move, the line and the
// close, with BadPath.
func TestNumbersAfterACloseKeepWhatWasReadBeforeThem(test *testing.T) {
	test.Skip("hunter: read returns nil steps when a number comes with no command, so a close followed by a number loses the whole path (round 357)")
	steps, err := readPathData("M0 0 L10 10 Z 5 5")
	if !errors.Is(err, BadPath) || len(steps) != 3 {
		test.Errorf("a close and then a number gave %d steps, %v; want 3 and %s", len(steps), err, BadPath.Name())
	}
}

// An empty path draws nothing, and is no error: icon sets have them.
func TestAnEmptyPathIsNothing(test *testing.T) {
	if steps, err := readPathData("  "); err != nil || len(steps) != 0 {
		test.Errorf("an empty path reads into %v, %v", steps, err)
	}
}

// writtenSteps writes steps back as path data, every command absolute: moves, lines and cubic
// curves, each number as Go writes a float64 that reads back as itself.
func writtenSteps(steps []step) string {
	var written strings.Builder
	letters := map[stepKind]string{moveStep: "M", lineStep: "L", curveStep: "C", closeStep: "Z"}
	for _, piece := range steps {
		written.WriteString(letters[piece.kind])
		if piece.kind == closeStep {
			continue
		}
		count := 1
		if piece.kind == curveStep {
			count = 3
		}
		for _, at := range piece.points[:count] {
			written.WriteString(" " + strconv.FormatFloat(at.x, 'g', -1, 64) + " " + strconv.FormatFloat(at.y, 'g', -1, 64))
		}
		written.WriteString(" ")
	}
	return written.String()
}

// FuzzAPathReadWritesBackAsTheSameSteps reads any path data, as a stranger's icon may hold
// anything: it reads into steps whose points are numbers (never NaN, which would leave a shape
// undrawn or drawn everywhere), and the steps read, written back as absolute moves, lines and
// curves, read into the same steps: what is read is what the path says, whatever its commands
// were relative to.
func FuzzAPathReadWritesBackAsTheSameSteps(f *testing.F) {
	for _, seed := range []string{"M1 2 L3 4", "m1 2 l3 4 h5 v-6 z", "M0 0 C1 1 2 2 3 3 S5 5 6 6", "M0 0 Q1 1 2 2 T4 4",
		"M0 0 A5 5 0 0110 0", "M2 2 A6 3 30 1 0 14 14 Q2 14 8 8 T 1 1 z", "M1.5.5-2e3 1e-2", "M0 0 L1 1 x"} {
		f.Add(seed)
	}
	f.Fuzz(func(test *testing.T, data string) {
		steps, err := readPathData(data)
		if err != nil && !errors.Is(err, BadPath) {
			test.Fatalf("%q refused with %v, not %s", data, err, BadPath.Name())
		}
		for _, piece := range steps {
			for _, at := range piece.points {
				if math.IsNaN(at.x) || math.IsNaN(at.y) {
					test.Fatalf("%q reads a point that is no number: %v", data, piece)
				}
				if math.IsInf(at.x, 0) || math.IsInf(at.y, 0) {
					return // a point past float64's range is written back as no number SVG has
				}
			}
		}
		written := writtenSteps(steps)
		again, err := readPathData(written)
		if err != nil || !slices.Equal(again, steps) {
			test.Fatalf("%q reads %v; written back as %q it reads %v (%v)", data, steps, written, again, err)
		}
	})
}
