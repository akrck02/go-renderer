package svg

import "testing"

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
