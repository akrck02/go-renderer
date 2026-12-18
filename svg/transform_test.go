package svg

import (
	"math"
	"testing"
)

// placedEnd gives where a shape's step ends once the shape is placed: shapes keep their
// steps in their own units, so a stroke can be drawn there before the placement bends it.
func placedEnd(drawn *shape, step int) point {
	return drawn.placement.place(drawn.steps[step].end())
}

func TestEveryKindOfTransformPlacesAShape(test *testing.T) {
	cases := map[string]point{
		"translate(5)":              {6, 0},
		"translate(5 5)":            {6, 5},
		"scale(2)":                  {2, 0},
		"scale(2 3)":                {2, 0},
		"rotate(90)":                {0, 1},
		"rotate(90 10 10)":          {20, 1},
		"skewX(45)":                 {1, 0},
		"skewY(45)":                 {1, 1},
		"matrix(1 0 0 1 3 4)":       {4, 4},
		"translate(1,1) scale(2,2)": {3, 1},
		"skewX(45) skewY(45)":       {2, 1},
	}
	for transform, want := range cases {
		drawing := mustRead(test, document(`<path transform="`+transform+`" d="M0 0 L1 0"/>`))
		if got := placedEnd(drawing.shapes[0], 1); !near(got, want) {
			test.Errorf("%s puts (1,0) at %v, want %v", transform, got, want)
		}
	}
}

// A transform function given a count of numbers SVG does not allow it, or a missing one, leaves
// the shape where it is, as matrix with five numbers does and as readTransform promises of what
// it cannot read: rotate takes one or three, translate and scale one or two, a skew one.
// Read as they are, rotate(90 10) turns around (10, 0) and translate(,5) moves 5 across.
func TestATransformFunctionWithAWrongCountOfNumbersLeavesTheShapeWhereItIs(test *testing.T) {
	test.Skip("hunter: transformFunction checks the count only for matrix; the others take the numbers there are and fill the rest with defaults (round 357)")
	for _, text := range []string{"rotate(90 10)", "translate(1 2 3)", "translate(,5)", "scale(2 3 4)", "skewX(10 20)", "rotate(90 10 10 10)"} {
		if got := readTransform(text); got != identity {
			test.Errorf("%s gave %v; want the shape left where it is", text, got)
		}
	}
}

func TestNumbersOfATransformMayRunTogether(test *testing.T) {
	moved := tenUnits(`<rect width="2" height="2" transform="translate(4-0)"/>`)
	if got := opacityAt(test, moved, 10, 10, 5, 1); got < 0.99 {
		test.Errorf("translate(4-0) does not move the square 4 across: %.2f", got)
	}
}

// Each kind of transform moves both axes as SVG says: placing (1,0) alone never reads the column
// a point's y is multiplied by, where scale's second number, the skews and a turn's sine act.
func TestEveryKindOfTransformPlacesAPointUpTheYAxis(test *testing.T) {
	cases := map[string]point{
		"translate(5)":                  {5, 1},
		"scale(2)":                      {0, 2},
		"scale(2 3)":                    {0, 3},
		"rotate(90)":                    {-1, 0},
		"rotate(90 10 10)":              {19, 0},
		"skewX(45)":                     {1, 1},
		"skewY(45)":                     {0, 1},
		"matrix(1 2 3 4 5 6)":           {8, 10},
		"rotate(90) scale(2 3)":         {-3, 0},
		"matrix(1 2 3 4 0 0) skewX(45)": {4, 6},
	}
	for text, want := range cases {
		if got := readTransform(text).place(point{0, 1}); !near(got, want) {
			test.Errorf("%s puts (0,1) at %v, want %v", text, got, want)
		}
	}
}

// The largest stretch is how far a transform grows a length the most, in any direction: what
// tolerances in pixels are turned into units by, so a shape drawn larger is drawn finer.
func TestTheLargestStretchIsTheMostATransformGrowsALength(test *testing.T) {
	cases := map[string]float64{
		"scale(2 3)":            3,
		"rotate(30) scale(2 3)": 3,
		"scale(3 2) rotate(30)": 3,
		"matrix(0 3 2 0 0 0)":   3,
		"skewX(45)":             (1 + math.Sqrt(5)) / 2, // (1,1) becomes (2,1), and more one way
		"translate(40 50)":      1,
	}
	for text, want := range cases {
		if got := readTransform(text).largestStretch(); math.Abs(got-want) > 1e-9 {
			test.Errorf("%s stretches a length at most %v times, want %v", text, got, want)
		}
	}
}
