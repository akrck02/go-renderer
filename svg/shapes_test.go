package svg

import (
	"math"
	"strings"
	"testing"
)

func TestEachShapeReadsIntoAPath(test *testing.T) {
	cases := map[string]string{
		"path":         `<path d="M2 2 L22 22"/>`,
		"rect":         `<rect x="2" y="2" width="20" height="20"/>`,
		"rounded rect": `<rect x="2" y="2" width="20" height="20" rx="4"/>`,
		"circle":       `<circle cx="12" cy="12" r="10"/>`,
		"ellipse":      `<ellipse cx="12" cy="12" rx="10" ry="5"/>`,
		"line":         `<line x1="2" y1="2" x2="22" y2="22"/>`,
		"polyline":     `<polyline points="2,2 22,2 22,22"/>`,
		"polygon":      `<polygon points="2 2 22 2 22 22"/>`,
	}
	for name, inside := range cases {
		drawing := mustRead(test, document(inside))
		if len(drawing.shapes) != 1 || len(drawing.shapes[0].steps) < 2 {
			test.Errorf("a %s reads into %d shapes, want one with its steps", name, len(drawing.shapes))
			continue
		}
		bounds := outlineBounds(drawing.shapes[0].steps)
		if bounds.x < 2-1e-6 || bounds.y < 2-1e-6 || bounds.x+bounds.width > 22+1e-6 || bounds.y+bounds.height > 22+1e-6 {
			test.Errorf("a %s spans %+v, outside where it was drawn", name, bounds)
		}
	}
	if drawing := mustRead(test, document("")); drawing.viewBox != (rectangle{0, 0, 24, 24}) {
		test.Errorf("the view box is %+v, want 0 0 24 24", drawing.viewBox)
	}
}

// A rectangle's corners are rounded as SVG says: rx or ry given alone stands for both, and a
// radius of zero leaves the corners square. Here a square 10 a side whose radii of 5 make it a
// circle, which leaves its corner pixel empty and fills the middle of its sides.
func TestARectanglesCornersAreRoundedByEitherRadius(test *testing.T) {
	cases := []struct {
		name, radii string
		corner      float64
	}{
		{"rx alone", `rx="5"`, 0},
		{"ry alone", `ry="5"`, 0},
		{"rx with a ry of zero", `rx="5" ry="0"`, 1},
		{"neither", ``, 1},
	}
	for _, each := range cases {
		source := tenUnits(`<rect width="10" height="10" ` + each.radii + `/>`)
		if corner := opacityAt(test, source, 10, 10, 0, 0); math.Abs(corner-each.corner) > 0.3 {
			test.Errorf("%s: the corner pixel is %.2f covered, want %v", each.name, corner, each.corner)
		}
		if side := opacityAt(test, source, 10, 10, 0, 5); side < 0.9 {
			test.Errorf("%s: the middle of the left side is %.2f covered, want it nearly whole", each.name, side)
		}
	}
}

// A rectangle, circle or ellipse with a side or a radius of zero is not drawn at all, as SVG says
// ("a value of zero disables rendering"): not even its stroke, which would otherwise draw it as
// a line.
func TestAShapeOfNoWidthOrHeightIsNotDrawnEvenStroked(test *testing.T) {
	for _, shape := range []string{
		`<rect x="2" y="2" width="0" height="6"/>`,
		`<rect x="2" y="2" width="6" height="0"/>`,
		`<ellipse cx="5" cy="5" rx="0" ry="3"/>`,
		`<ellipse cx="5" cy="5" rx="3" ry="0"/>`,
		`<circle cx="5" cy="5" r="0"/>`,
	} {
		stroked := strings.Replace(shape, "/>", ` stroke="#000" stroke-width="2"/>`, 1)
		if area, _ := coveredArea(test, tenUnits(stroked), 10); area > 0 {
			test.Errorf("%s covers %.1f pixels, want none", stroked, area)
		}
	}
}
