package overlay

import (
	"math"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

func TestALineOfTextIsAsTallAsABrowserMakesIt(t *testing.T) {
	loaded, err := loadFonts(Fonts{})
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{13, 14, 17, 19, 34} {
		exact, err := loaded.parsed[regularFace].Metrics(nil, fixed.I(size), font.HintingNone)
		if err != nil {
			t.Fatal(err)
		}
		measured := loaded.metrics(regularFace, size)
		wantAscent, wantDescent := math.Round(float64(exact.Ascent)/64), math.Round(float64(exact.Descent)/64)
		if float64(measured.ascent) != wantAscent || float64(measured.descent) != wantDescent {
			t.Errorf("at %d px the ascent and descent are %v and %v, not the font's own rounded: %v and %v",
				size, measured.ascent, measured.descent, wantAscent, wantDescent)
		}
	}
}

func TestLettersThatFitTogetherAreMeasuredCloser(t *testing.T) {
	fonts, err := SystemFonts()
	if err != nil {
		t.Skip("no system font to try kerning with")
	}
	measurer, err := NewMeasurer(fonts)
	if err != nil {
		t.Fatal(err)
	}
	loaded := measurer.fonts
	face := loaded.face(regularFace, 40)
	kern := toPixels(face.Kern('A', 'V'))
	if kern == 0 {
		t.Skip("the system font has no kerning for «AV»")
	}
	together := measurer.MeasureText("AV", 40, 0, 1).Width
	apart := measurer.MeasureText("A", 40, 0, 1).Width + measurer.MeasureText("V", 40, 0, 1).Width
	if together != apart+kern {
		t.Errorf("«AV» is %v wide; its letters apart are %v, and the font kerns them by %v", together, apart, kern)
	}
}

// A line is as wide as its face's own advances and kerning pairs add up to: measuring takes each
// glyph's advance from the same lookup that tells the face draws it, and must not lose any of it.
func TestALineIsAsWideAsItsAdvancesAndKerningsAddUp(t *testing.T) {
	fonts, err := SystemFonts()
	if err != nil {
		t.Skip("no system font with kerning to measure")
	}
	loaded, err := loadFonts(fonts)
	if err != nil {
		t.Fatal(err)
	}
	const size = 26
	face := loaded.face(regularFace, size)
	if face.Kern('A', 'V') == 0 {
		t.Skip("the system font has no kerning for «AV»")
	}
	text := []rune("AVATAR To WAVE, yes.")
	expected, previous := fixed.Int26_6(0), noLetter
	for _, character := range text {
		advance, _ := face.GlyphAdvance(character)
		if previous != noLetter {
			expected += face.Kern(previous, character)
		}
		expected += advance
		previous = character
	}
	if width := loaded.lineWidth(text, regularFace, size); width != toPixels(expected) {
		t.Fatalf("the line is %v pixels wide, its advances and kernings add up to %v", width, toPixels(expected))
	}
}

// A line's face keeps its ASCII advances per size: each is the face's own, asked once, and a
// size's are never another's.
func TestALinesFaceKeepsEachSizesOwnAdvances(t *testing.T) {
	loaded, err := loadFonts(Fonts{Folders: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{13, 26, 13} {
		line := loaded.lineFace(regularFace, size)
		for character := rune(0); character < asciiCharacters; character++ {
			advance, own := line.ownAdvance(character)
			wantAdvance, wantOwn := ownAdvance(loaded.face(regularFace, size), character)
			if advance != wantAdvance || own != wantOwn {
				t.Fatalf("at %d pixels %q is kept as %v (%v), the face says %v (%v)", size, character, advance, own, wantAdvance, wantOwn)
			}
		}
	}
	if len(loaded.ownAdvances) != 2 {
		t.Fatalf("two sizes keep %d sets of advances", len(loaded.ownAdvances))
	}
}
