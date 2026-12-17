//go:build smallfonts && !ownfonts && !ownicons

package overlay

import (
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/overlay/lucide"
	"github.com/akrck02/go-renderer/scene"
)

// largestSmallFont is more than any of the cut fonts weighs, in bytes; the whole ones weigh 150 KB
// and more, and Lucide 900 KB.
const largestSmallFont = 32 * 1024

// Built with the smallfonts tag, the overlay draws with the cut fonts: each small, every
// character it draws on its own there, and only SmallIcons drawn as icons.
func TestTheSmallfontsTagBuildsInTheCutFonts(test *testing.T) {
	for _, data := range [][]byte{defaultFonts.regular, defaultFonts.medium, defaultFonts.bold, defaultFonts.mono, lucide.Font()} {
		if len(data) == 0 || len(data) > largestSmallFont {
			test.Errorf("a built-in font weighs %d bytes, want a cut one", len(data))
		}
	}
	loaded, err := loadFonts(Fonts{Folders: []string{}})
	if err != nil {
		test.Fatal(err)
	}
	for _, name := range []faceName{textFace, strongFace, regularFace, monoFace} {
		for _, character := range commonCharacters() {
			if _, found := loaded.face(name, 16).GlyphAdvance(character); !found {
				test.Errorf("face %d lacks %q", name, character)
			}
		}
	}
	for _, name := range lucide.SmallIcons {
		if character, found := lucide.Codepoint(name); !found || !loaded.drawsIcon(character) {
			test.Errorf("the icon %q is not built in", name)
		}
	}
	if _, found := lucide.Codepoint("sailboat-wheel-that-is-not-kept"); found {
		test.Error("an unknown icon is known")
	}
	if bike, _ := lucide.Codepoint("bike"); loaded.drawsIcon(bike) {
		test.Error("the cut icon font draws bike, an icon outside SmallIcons")
	}
}

// beyondLatin1 are characters the whole Go fonts draw and the cut ones leave out: Greek,
// Cyrillic and Latin Extended.
var beyondLatin1 = []rune{'Ω', 'Ж', 'ł'}

// Built with the tag, a character beyond Latin-1 is not in the built-in fonts but is still drawn,
// with the system's font, where the system has one; with no system fonts it is a question mark.
func TestASmallBuildDrawsWhatTheCutFontsLackWithTheSystemsFonts(test *testing.T) {
	loaded, err := loadFonts(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	measurer, err := NewMeasurer(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	nowhere, err := NewMeasurer(Fonts{Folders: []string{}})
	if err != nil {
		test.Fatal(err)
	}
	question := measurer.MeasureText("?", 16, draw2d.Regular, 1).Width
	for _, character := range beyondLatin1 {
		if _, own := ownAdvance(loaded.face(textFace, 16), character); own {
			test.Errorf("the cut text font has %q", character)
		}
		if loaded.faceFor(textFace, 16, character) == nil {
			test.Skipf("this system has no font for %q", character)
		}
		if width := measurer.MeasureText(string(character), 16, draw2d.Regular, 1).Width; width <= 0 || width == question {
			test.Errorf("%q measures %v, a question mark %v: it was not drawn with the system's font", character, width, question)
		}
		if width := nowhere.MeasureText(string(character), 16, draw2d.Regular, 1).Width; width != question {
			test.Errorf("with no system fonts %q measures %v, want a question mark's %v", character, width, question)
		}
	}
}

// Built with the tag, a label asking for an icon outside SmallIcons draws nothing and says so
// once, as one asking for an icon Lucide never had.
func TestASmallBuildReportsAnIconItLeftOutOnce(test *testing.T) {
	painter := newTestPainter(test)
	var warnings []error
	painter.Warn = func(problem error) { warnings = append(warnings, problem) }
	overlay := &scene.Overlay{}
	overlay.AddLabel(&scene.Label{Icon: "bike", Point: graphics.Vector{0, 0, 0, 1}})
	for range 3 {
		if quads := painter.paint(overlay, nil, testFrame()); len(quads) != 0 {
			test.Fatalf("a left-out icon alone draws nothing, got %d quads", len(quads))
		}
	}
	if len(warnings) != 1 || !failure.Is(warnings[0], IconNotInFont) || !strings.Contains(warnings[0].Error(), "bike") {
		test.Errorf("want one warning naming the icon, got %v", warnings)
	}
}
