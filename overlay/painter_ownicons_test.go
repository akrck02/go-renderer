//go:build ownicons

package overlay

import (
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// What a program built with the ownicons tag gets, as the overlay guide promises: no Lucide, so
// icons come only from Fonts.Icons.

// Built with the tag and given no icon font, a label's icon draws nothing and one warning says
// why, however many icons ask; given Fonts.Icons, the icon draws.
func TestAnOwnIconsBuildDrawsIconsOnlyFromTheFontItIsGiven(test *testing.T) {
	regular := readFontFile(test, "smallfonts/Go-Regular.ttf") // given, so the test runs with ownfonts too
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
