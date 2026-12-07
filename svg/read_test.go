package svg

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// document wraps shapes in an SVG of 24 units a side, as icon sets draw them.
func document(inside string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24">` + inside + `</svg>`
}

func mustRead(test *testing.T, source string) *Drawing {
	test.Helper()
	drawing, err := Read([]byte(source))
	if err != nil {
		test.Fatal(err)
	}
	return drawing
}

func TestADocumentThatIsNotSVGHasItsCode(test *testing.T) {
	for _, source := range []string{"not xml at all <", `<html><body/></html>`, ""} {
		if _, err := Read([]byte(source)); !errors.Is(err, NotAnSVG) {
			test.Errorf("%q: %v, not %s", source, err, NotAnSVG.Name())
		}
	}
}

// A path that cannot be read is told by its code, and the rest of the drawing is kept, as a
// browser draws what it could read.
func TestABadPathIsToldAndTheRestIsKept(test *testing.T) {
	drawing, err := Read([]byte(document(`<path d="M0 0 L1 1 X"/><path d="M0 0 L2 2"/>`)))
	if !errors.Is(err, BadPath) {
		test.Errorf("the bad path gives %v, not %s", err, BadPath.Name())
	}
	if drawing == nil || len(drawing.shapes) != 2 {
		test.Errorf("the drawing keeps %v, want both paths, the first up to its error", drawing)
	}
}

func TestADocumentWithWhatIsNotDrawnStillGivesItsShapes(test *testing.T) {
	drawing := mustRead(test, document(
		`<defs><clipPath id="clip"><rect width="1" height="1"/></clipPath></defs>`+
			`<mask id="hole"><rect width="24" height="24" fill="#fff"/></mask>`+
			`<text x="1" y="1">words</text>`+
			`<g clip-path="url(#clip)" mask="url(#hole)"><path d="M0 0 L1 1"/></g>`))
	if len(drawing.shapes) != 1 {
		test.Errorf("the document gives %d shapes, want only its one path", len(drawing.shapes))
	}
}

// Every use of one shape shares the steps read for it: read again and kept for each use, a long
// path used many times takes memory in proportion to both.
func TestTheUsesOfAShapeShareItsSteps(test *testing.T) {
	drawing, err := Read([]byte(usedPath(100, 3)))
	if err != nil {
		test.Fatal(err)
	}
	if len(drawing.shapes) != 3 {
		test.Fatalf("%d shapes, want 3", len(drawing.shapes))
	}
	for _, used := range drawing.shapes[1:] {
		if &used.steps[0] != &drawing.shapes[0].steps[0] {
			test.Errorf("a use holds its own copy of the shape's steps")
		}
	}
}

// A document whose shapes hold more steps together than are read is refused with its code, even
// when each shape is small: 1,025 uses of a path of 1,024 lines are over a million steps.
func TestShapesHoldingTooManyStepsAreRefused(test *testing.T) {
	if _, err := Read([]byte(usedPath(1024, 1025))); !errors.Is(err, TooManySteps) {
		test.Errorf("%v, not %s", err, TooManySteps.Name())
	}
	if _, err := Read([]byte(usedPath(1024, 1000))); err != nil {
		test.Errorf("1,000 uses of a path of 1,024 lines were refused: %v", err)
	}
}

// A document nested deeper than is read is refused with its code; one as deep as is read is drawn.
func TestElementsNestedTooDeepAreRefused(test *testing.T) {
	nested := func(depth int) []byte {
		return []byte(`<svg viewBox="0 0 10 10">` + strings.Repeat("<g>", depth) + `<rect width="5" height="5"/>` + strings.Repeat("</g>", depth) + `</svg>`)
	}
	if _, err := Read(nested(largestNesting)); !errors.Is(err, TooDeep) {
		test.Errorf("%d groups in the root: %v, not %s", largestNesting, err, TooDeep.Name())
	}
	if _, err := Read(nested(largestNesting - 2)); err != nil {
		test.Errorf("%d groups in the root were refused: %v", largestNesting-2, err)
	}
}

// usedPath is an SVG whose one path of points lines is used uses times.
func usedPath(points, uses int) string {
	var text strings.Builder
	text.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><defs><path id="long" d="M0 0`)
	for index := range points {
		fmt.Fprintf(&text, " L%d %d", index%10, index%7)
	}
	text.WriteString(`"/></defs>`)
	for range uses {
		text.WriteString(`<use href="#long"/>`)
	}
	text.WriteString(`</svg>`)
	return text.String()
}

// patience is how long a picture of a few pixels may take before a test calls it stuck
const patience = 5 * time.Second

// Icon themes come from anyone, so a file with numbers no icon needs must still give a picture,
// quickly, and never stop the program that draws it.
func TestNumbersOutOfRangeNeitherStopNorHangTheDrawing(test *testing.T) {
	sources := map[string]string{
		"an arc of a huge radius":                  document(`<path d="M0 0 A1e200 1e200 0 0 1 10 0"/>`),
		"an arc of a tiny radius":                  document(`<path d="M0 0 A1e-200 1e-200 0 0 1 10 0"/>`),
		"a stroke of infinite width":               stroked("M2 2 L8 8", `stroke-width="Inf"`),
		"a view box that is no number":             `<svg viewBox="NaN 0 24 24"><rect width="4" height="4"/></svg>`,
		"dashes too small to see":                  stroked("M0 0 L10 10", `stroke-dasharray="1e-300"`),
		"dashes along a line far past the picture": stroked("M0 0 L1e12 0", `stroke-dasharray="1"`),
	}
	for name, source := range sources {
		drawn := make(chan error, 1)
		go func() {
			defer func() {
				if stop := recover(); stop != nil {
					drawn <- nil
					test.Errorf("%s stops the drawing: %v", name, stop)
				}
			}()
			drawing, err := Read([]byte(source))
			if err == nil {
				drawing.Picture(16, 16)
			}
			drawn <- err
		}()
		select {
		case <-drawn:
		case <-time.After(patience):
			test.Fatalf("%s is still drawing after %v", name, patience)
		}
	}
}
