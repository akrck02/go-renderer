//go:build ownfonts

package overlay

import (
	"errors"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// What a program built with the ownfonts tag gets, as the overlay guide promises: no font of its
// own, so it must give a Regular; every other face drawn with it; and icons only from Fonts.Icons.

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

// Built with the tag and given no icon font, a label's icon draws nothing and one warning says
// why, however many icons ask; given Fonts.Icons, the icon draws.
func TestAnOwnFontsBuildDrawsIconsOnlyFromTheFontItIsGiven(test *testing.T) {
	regular := readFontFile(test, "smallfonts/Go-Regular.ttf")
	painter, err := NewPainter(Fonts{Regular: regular})
	if err != nil {
		test.Fatal(err)
	}
	var warnings []string
	painter.Warn = func(message string) { warnings = append(warnings, message) }
	overlay := &scene.Overlay{}
	overlay.AddLabel(&scene.Label{Icon: "anchor", Point: graphics.Vector{0, 0, 0, 1}})
	overlay.AddLabel(&scene.Label{Icon: "clock", Point: graphics.Vector{0, 0, 0, 1}})
	for range 3 {
		if quads := painter.Paint(overlay, nil, testFrame()); len(quads) != 0 {
			test.Fatalf("icons with no icon font draw nothing, got %d quads", len(quads))
		}
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "Fonts.Icons") {
		test.Errorf("want one warning pointing at Fonts.Icons, got %v", warnings)
	}
	given, err := NewPainter(Fonts{Regular: regular, Icons: readFontFile(test, "lucide/lucide-small.ttf")})
	if err != nil {
		test.Fatal(err)
	}
	if quads := given.Paint(overlay, nil, testFrame()); len(quads) == 0 {
		test.Error("icons given in Fonts.Icons drew nothing")
	}
}
