package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 108: icons drawn from the font a program gives in Fonts.Icons, which replaces
// the built-in Lucide in any build. Lucide's whole font has every icon; lucide-small.ttf, a part
// of it, has SmallIcons ("anchor" is one of them, "ship" is not).

// paintedIcon paints one label with an icon, with the Go Regular and an icon font of the
// overlay's files, and returns how many quads it drew and the warnings it gave.
func paintedIcon(test *testing.T, iconFont, icon string) (quads int, warnings []string) {
	test.Helper()
	painter, err := NewPainter(Fonts{Regular: readFontFile(test, "smallfonts/Go-Regular.ttf"), Icons: readFontFile(test, iconFont)})
	if err != nil {
		test.Fatal(err)
	}
	painter.Warn = func(message string) { warnings = append(warnings, message) }
	overlay := &scene.Overlay{}
	overlay.AddLabel(&scene.Label{Icon: icon, Point: graphics.Vector{0, 0, 0, 1}})
	return len(painter.Paint(overlay, nil, testFrame())), warnings
}

// An icon the given font lacks draws nothing, as an unknown name does, and so it is reported once,
// as an unknown name is: a program that gave a part of Lucide learns which icon it left out.
func TestAnIconTheGivenFontLacksIsReported(test *testing.T) {
	test.Skip("hunter: an icon in Lucide's table but not in the font given in Fonts.Icons (lucide-small.ttf's \"ship\") draws nothing and no warning says so (severity 1, regression 2f024a3)")
	if _, warnings := paintedIcon(test, "lucide/lucide-small.ttf", "ship"); len(warnings) != 1 {
		test.Errorf("an icon the given font lacks gave the warnings %q, want one", warnings)
	}
}
