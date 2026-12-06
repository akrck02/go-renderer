package svg

import (
	"errors"
	"strings"
	"testing"
)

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
