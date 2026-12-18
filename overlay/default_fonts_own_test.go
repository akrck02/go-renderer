//go:build ownfonts

package overlay

import (
	"errors"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// What a program built with the ownfonts tag gets, as the overlay guide promises: no text font of
// its own, so it must give a Regular, and every other face drawn with it.

// Built with the tag, Fonts with no Regular has nothing to draw text with, and says so by its code.
func TestAnOwnFontsBuildNeedsARegularFont(test *testing.T) {
	if _, err := NewPainter(Fonts{}); !errors.Is(err, FontMissing) {
		test.Errorf("no fonts gave %v, want %s", err, FontMissing.Name())
	}
	if _, err := NewMeasurer(Fonts{Medium: readFontFile(test, "smallfonts/Go-Medium.ttf")}); !errors.Is(err, FontMissing) {
		test.Errorf("a Medium alone gave %v, want %s", err, FontMissing.Name())
	}
}

// Built with the tag, a Regular alone draws every face: medium, bold and mono text.
func TestAnOwnFontsBuildDrawsEveryFaceWithItsRegular(test *testing.T) {
	measurer, err := NewMeasurer(Fonts{Regular: readFontFile(test, "smallfonts/Go-Regular.ttf")})
	if err != nil {
		test.Fatal(err)
	}
	for _, weight := range []draw2d.Weight{draw2d.Regular, draw2d.Medium, draw2d.Bold, draw2d.Mono} {
		if width := measurer.MeasureText("Harbour", 16, weight, 1).Width; width <= 0 {
			test.Errorf("weight %v measures %v", weight, width)
		}
	}
}
