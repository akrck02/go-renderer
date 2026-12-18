package lucide

import (
	"os"
	"testing"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Lucide keeps the names of icons it has withdrawn (the brands' logos) with an empty drawing; an
// icon the table offers must draw something, or a program asking HasIcon is told a lie. The
// table is checked against lucide.ttf, the font it is generated from, in every build: Font() is
// only a part of it with the smallfonts tag, and nothing with ownicons.
func TestEveryIconTheTableNamesHasADrawing(test *testing.T) {
	data, err := os.ReadFile("lucide.ttf")
	if err != nil {
		test.Fatal(err)
	}
	parsed, err := sfnt.Parse(data)
	if err != nil {
		test.Fatal(err)
	}
	var buffer sfnt.Buffer
	for name, character := range codepoints {
		index, err := parsed.GlyphIndex(&buffer, character)
		if err != nil || index == 0 {
			test.Errorf("%q has no character in the font", name)
			continue
		}
		segments, err := parsed.LoadGlyph(&buffer, index, fixed.I(drawingSize), nil)
		if err != nil || len(segments) == 0 {
			test.Errorf("%q is drawn empty", name)
		}
	}
}

const drawingSize = 24 // pixels; any size shows whether a drawing is empty

// A name that is no Lucide icon has no character: nothing, another case, a space at the end, a
// name Lucide never had. Names are matched exactly, as lucide.dev writes them.
func TestANameThatIsNoIconHasNoCharacter(test *testing.T) {
	for _, name := range []string{"", "Anchor", "anchor ", " anchor", "sea-serpent", "anchor\x00"} {
		if character, found := Codepoint(name); found {
			test.Errorf("%q is the character %#x", name, character)
		}
	}
	if _, found := Codepoint("anchor"); !found {
		test.Error("anchor, a Lucide icon, has no character")
	}
}
