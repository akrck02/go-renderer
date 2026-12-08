//go:build ownfonts && !ownicons

package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Built with the ownfonts tag and without ownicons, a program that brings its text fonts (an Android phone's
// Roboto) still draws Lucide's icons, as Go UI's Material pieces do, with no icon font to give:
// the whole of Lucide, or SmallIcons with the smallfonts tag too.
func TestAnOwnFontsBuildStillDrawsTheBuiltInIcons(test *testing.T) {
	painter, err := NewPainter(Fonts{Regular: readFontFile(test, "smallfonts/Go-Regular.ttf")})
	if err != nil {
		test.Fatal(err)
	}
	overlay := &scene.Overlay{}
	overlay.AddLabel(&scene.Label{Icon: "anchor", Point: graphics.Vector{0, 0, 0, 1}})
	if quads := painter.Paint(overlay, nil, testFrame()); len(quads) == 0 {
		test.Error("an icon of the built-in Lucide drew nothing")
	}
}
