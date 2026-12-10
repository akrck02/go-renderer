package svg

import "testing"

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
	}
	for transform, want := range cases {
		drawing := mustRead(test, document(`<path transform="`+transform+`" d="M0 0 L1 0"/>`))
		if got := placedEnd(drawing.shapes[0], 1); !near(got, want) {
			test.Errorf("%s puts (1,0) at %v, want %v", transform, got, want)
		}
	}
}

func TestNumbersOfATransformMayRunTogether(test *testing.T) {
	moved := tenUnits(`<rect width="2" height="2" transform="translate(4-0)"/>`)
	if got := opacityAt(test, moved, 10, 10, 5, 1); got < 0.99 {
		test.Errorf("translate(4-0) does not move the square 4 across: %.2f", got)
	}
}
