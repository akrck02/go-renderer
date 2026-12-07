package svg

import (
	"math"
	"testing"
)

func TestASquareHalfOverAPixelCoversHalfOfIt(test *testing.T) {
	source := `<svg viewBox="0 0 4 4"><rect width="1.5" height="4"/></svg>`
	for x, want := range []float64{1, 0.5, 0} {
		if got := opacityAt(test, source, 4, 4, x, 1); math.Abs(got-want) > 0.04 {
			test.Errorf("pixel %d is %.2f covered, want %.2f", x, got, want)
		}
	}
}

func TestARingIsFilledAsEachRuleSays(test *testing.T) {
	// two squares drawn the same way round: non-zero fills the inner one too, even-odd leaves a hole
	ring := `M0 0 H8 V8 H0 Z M2 2 H6 V6 H2 Z`
	nonZero := `<svg viewBox="0 0 8 8"><path d="` + ring + `"/></svg>`
	evenOdd := `<svg viewBox="0 0 8 8"><path fill-rule="evenodd" d="` + ring + `"/></svg>`
	if opacityAt(test, nonZero, 8, 8, 4, 4) < 0.99 || opacityAt(test, nonZero, 8, 8, 1, 1) < 0.99 {
		test.Error("non-zero leaves part of the two squares empty")
	}
	if opacityAt(test, evenOdd, 8, 8, 4, 4) > 0.01 || opacityAt(test, evenOdd, 8, 8, 1, 1) < 0.99 {
		test.Error("even-odd does not leave the inner square as a hole")
	}
	// the inner square drawn the other way round: now non-zero leaves the hole too
	turned := `<svg viewBox="0 0 8 8"><path d="M0 0 H8 V8 H0 Z M2 2 V6 H6 V2 Z"/></svg>`
	if opacityAt(test, turned, 8, 8, 4, 4) > 0.01 || opacityAt(test, turned, 8, 8, 1, 1) < 0.99 {
		test.Error("non-zero fills an inner square drawn the other way round")
	}
}

// A self-crossing star is filled as each rule says: its middle is inside under non-zero, which
// counts how the edges wind, and outside under even-odd, which counts how many were crossed.
func TestASelfCrossingStarIsFilledAsEachRuleSays(test *testing.T) {
	star := `<path d="M8 1 L12 15 L1 6 H15 L4 15 Z"`
	if _, middle := coveredArea(test, sixteenUnits(star+`/>`), 160); middle[3] != 255 {
		test.Errorf("under non-zero the star's middle shows %v", middle)
	}
	if _, middle := coveredArea(test, sixteenUnits(star+` fill-rule="evenodd"/>`), 160); middle[3] != 0 {
		test.Errorf("under even-odd the star's middle shows %v", middle)
	}
}

// A circle covers its area at every size it is drawn at: a dot of radius 1 in a 24-unit icon (the
// dots of a "more" icon), drawn 24 pixels a side, covers π pixels; a circle drawn in one pixel
// covers π/4 of it, and one 4,096 pixels across π/4 of its square. Curves cut into pieces a pixel
// long draw a small dot as a hexagon or a diamond, 10% light, so they are cut by how far a piece
// may stray from the curve in pixels instead.
func TestACircleCoversItsAreaAtEverySize(test *testing.T) {
	dot := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="1"/></svg>`
	whole := sixteenUnits(`<circle cx="8" cy="8" r="8"/>`)
	for _, circle := range []struct {
		name            string
		source          string
		side            int
		want, tolerance float64 // pixels, and a share of them
	}{
		{"a dot of radius 1 pixel", dot, 24, math.Pi, 0.03},
		{"a circle in one pixel", whole, 1, math.Pi / 4, 0.038},
		{"a circle 4,096 pixels across", whole, 4096, math.Pi / 4 * 4096 * 4096, 0.00127},
	} {
		if area, _ := coveredArea(test, circle.source, circle.side); math.Abs(area-circle.want) > circle.tolerance*circle.want {
			test.Errorf("%s covers %.3f pixels; want %.3f", circle.name, area, circle.want)
		}
	}
}
