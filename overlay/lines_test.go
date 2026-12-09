package overlay

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

func TestACharacterNoFontHasIsMeasuredAsAQuestionMark(test *testing.T) {
	loaded, err := loadFonts(withBuiltInFonts(test, Fonts{Folders: []string{}})) // no system font to find the character in
	if err != nil {
		test.Fatal(err)
	}
	measurer := &Measurer{fonts: loaded}
	width := func(text string) float32 { return measurer.MeasureText(text, 16, draw2d.Regular, 1).Width }
	if missing, asked := width("a\U000F0000b"), width("a?b"); missing != asked {
		test.Fatalf(`"a<private>b" measures %v, "a?b" %v`, missing, asked)
	}
}

func TestLettersThatFitTogetherAreMeasuredCloser(test *testing.T) {
	fonts, err := SystemFonts()
	if err != nil {
		test.Skip("no system font to try kerning with")
	}
	measurer, err := NewMeasurer(withBuiltInFonts(test, fonts))
	if err != nil {
		test.Fatal(err)
	}
	loaded := measurer.fonts
	face := loaded.face(regularFace, 40)
	kern := toPixels(face.Kern('A', 'V'))
	if kern == 0 {
		test.Skip("the system font has no kerning for «AV»")
	}
	together := measurer.MeasureText("AV", 40, 0, 1).Width
	apart := measurer.MeasureText("A", 40, 0, 1).Width + measurer.MeasureText("V", 40, 0, 1).Width
	if together != apart+kern {
		test.Errorf("«AV» is %v wide; its letters apart are %v, and the font kerns them by %v", together, apart, kern)
	}
}

// A line is as wide as its face's own advances and kerning pairs add up to: measuring takes each
// glyph's advance from the same lookup that tells the face draws it, and must not lose any of it.
func TestALineIsAsWideAsItsAdvancesAndKerningsAddUp(test *testing.T) {
	fonts, err := SystemFonts()
	if err != nil {
		test.Skip("no system font with kerning to measure")
	}
	loaded, err := loadFonts(withBuiltInFonts(test, fonts))
	if err != nil {
		test.Fatal(err)
	}
	const size = 26
	face := loaded.face(regularFace, size)
	if face.Kern('A', 'V') == 0 {
		test.Skip("the system font has no kerning for «AV»")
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
		test.Fatalf("the line is %v pixels wide, its advances and kernings add up to %v", width, toPixels(expected))
	}
}

// A line's face keeps its ASCII advances per size: each is the face's own, asked once, and a
// size's are never another's.
func TestALinesFaceKeepsEachSizesOwnAdvances(test *testing.T) {
	loaded, err := loadFonts(withBuiltInFonts(test, Fonts{Folders: []string{}}))
	if err != nil {
		test.Fatal(err)
	}
	for _, size := range []int{13, 26, 13} {
		line := loaded.lineFace(regularFace, size)
		for character := rune(0); character < asciiCharacters; character++ {
			advance, own := line.ownAdvance(character)
			wantAdvance, wantOwn := ownAdvance(loaded.face(regularFace, size), character)
			if advance != wantAdvance || own != wantOwn {
				test.Fatalf("at %d pixels %q is kept as %v (%v), the face says %v (%v)", size, character, advance, own, wantAdvance, wantOwn)
			}
		}
	}
	if len(loaded.lines) != 2 {
		test.Fatalf("two sizes keep %d sets of advances", len(loaded.lines))
	}
}

// clusterCut is a text and whether it may be cut before its last character.
type clusterCut struct {
	name string
	text string
	cut  bool
}

// clusterCuts are the places fitText may and may not cut a text. A character that belongs to the
// cluster before it keeps the cut away, after whatever letter or emoji it follows; a letter after
// a letter starts a cluster of its own. Several came from texts that fitted wrong on Android with
// Noto fonts installed: "प्रकाश" into "प्…", "काका" into "क…", "ทำทำ" into "ท…".
var clusterCuts = []clusterCut{
	{"an accent written apart", "e\u0301", false},
	{"a letter after a letter", "ab", true},
	{"a variation selector", "❤️", false},
	{"a skin tone", "\U0001F44D\U0001F3FD", false},
	{"a letter after a joiner", "\U0001F468‍\U0001F469", false},
	// a vowel sign with room of its own (a spacing mark) stays with its consonant
	{"Devanagari's vowel sign aa", "का", false},
	// Thai's sara am and Lao's am are letters (Lo), not marks, but Unicode keeps them as spacing marks
	{"Thai's am", "ทำ", false},
	{"Lao's am", "ກຳ", false},
	// a few spacing marks Unicode lets a text be cut before, as Myanmar's tall aa
	{"Myanmar's tall aa", "ခါ", true},
	// a consonant, a virama and a consonant are one conjunct (UAX #29, GB9c); only a virama joins them
	{"an Indic conjunct", "प्र", false},
	{"two consonants no virama joins", "पर", true},
	{"a word after a conjunct", "प्र र", true},
	// a Hangul syllable written as loose letters (jamo) is one syllable (GB6 to GB8, GraphemeBreakTest.txt)
	{"a leading consonant, then a vowel", "\u1100\u1161", false},
	{"a leading consonant, then a whole syllable", "ᄀ가", false},
	{"an open syllable, then a trailing consonant", "\uac00\u11a8", false},
	{"a closed syllable, then a trailing consonant", "각ᆨ", false},
	{"a leading consonant, then a trailing one", "ᄀᆨ", true},
	{"a closed syllable, then a vowel", "각ᅡ", true},
	{"two syllables", "가가", true},
	// a prepended mark, as the Arabic number sign, is written under the digits after it (GB9b)
	{"the Arabic number sign, then a digit", "؀١", false},
	{"the Arabic number sign, then a line break", "؀\n", true},
}

// fitText cuts a text only between grapheme clusters, as Unicode tells them (UAX #29): cutting
// inside one leaves half a letter, a syllable or an emoji, and changes the word.
func TestATextIsCutOnlyBetweenGraphemeClusters(test *testing.T) {
	for _, each := range clusterCuts {
		characters := []rune(each.text)
		last := len(characters) - 1
		if got := startsCluster(characters, last, 0); got != each.cut {
			test.Errorf("%s: a cut before %U is allowed %v, want %v", each.name, characters[last], got, each.cut)
		}
	}
}

// A tab is drawn as a space, so a text cut to fit may end at a tab as it may at a space: a name
// and the tabs that line it up ("Total\t\t\t…") keeps the whole name, not one letter fewer.
func TestATextIsCutAtItsTabsAsAtItsSpaces(test *testing.T) {
	painter := newTestPainter(test)
	const tabs = 30
	withSpaces := "Total" + strings.Repeat(" ", tabs)
	withTabs := "Total" + strings.Repeat("\t", tabs)
	box := painter.fonts.textWidth([]rune("Total      …"), textFace, 13) // pixels: the name and room after it
	spaced, _ := painter.fonts.fitText(nil, withSpaces, textFace, 13, box)
	tabbed, _ := painter.fonts.fitText(nil, withTabs, textFace, 13, box)
	if len(tabbed) != len(spaced) {
		test.Fatalf("cut to %d pixels, the text with spaces keeps %q, the text with tabs %q", box, string(spaced), string(tabbed))
	}
}

// An accent written apart from its letter (decomposed, as macOS writes file names) is one letter
// with the accent above it, as wide as the letter written whole: the Go fonts' combining acute is
// a spacing glyph, so it must be joined to its letter before it is drawn.
func TestADecomposedAccentIsAsWideAsTheLetterWrittenWhole(test *testing.T) {
	painter := newTestPainter(test)
	whole := painter.fonts.textWidth([]rune("café"), textFace, 13)
	decomposed := painter.fonts.textWidth([]rune("café"), textFace, 13)
	if decomposed != whole {
		test.Fatalf("\"cafe\\u0301\" is %d pixels wide, \"café\" %d", decomposed, whole)
	}
}

// A text cut to fit keeps a flag whole or leaves it out: half a flag is a lone letter.
func TestFittingATextNeverCutsAFlagInHalf(test *testing.T) {
	painter := newTestPainter(test)
	flags := strings.Repeat("\U0001F1EA\U0001F1F8", 7)
	fitted, _ := painter.fonts.fitText(nil, flags, textFace, 13, 30)
	if regional := len(fitted) - 1; regional%2 != 0 {
		test.Fatalf("the fitted text %q holds %d regional indicators, half a flag", string(fitted), regional)
	}
}

// A long notice (an error that quotes a path, a pasted paragraph) is cut to fit every frame: the
// cut must cost a frame about what a short notice does, not a measure of every shorter text.
func TestALongNoticeIsCutWithoutAGarbageOfShorterCopies(test *testing.T) {
	painter := newTestPainter(test)
	long := &scene.Overlay{Notices: []scene.Notice{{Text: strings.Repeat("abcdefghij ", 100)}}}
	frame := Frame{Width: 800, Height: 600, Scale: 1}
	painter.Paint(long, nil, frame)
	const fewAllocations = 10
	if allocations := testing.AllocsPerRun(2, func() { painter.Paint(long, nil, frame) }); allocations > fewAllocations {
		test.Fatalf("a frame with a long notice allocates %v times", allocations)
	}
}

// A single word longer than its box is cut with an ellipsis that fits the box.
func TestAWordLongerThanItsBoxEndsInAnEllipsisThatFits(test *testing.T) {
	painter := newTestPainter(test)
	const box = 60
	fitted, _ := painter.fonts.fitText(nil, strings.Repeat("w", 40), textFace, 13, box)
	if fitted[len(fitted)-1] != '…' || painter.fonts.textWidth(fitted, textFace, 13) > box {
		test.Fatalf("%q does not end in an ellipsis within %d pixels", string(fitted), box)
	}
}

// In a font without an ellipsis, with no system fonts, the ellipsis is drawn as a question mark:
// a text cut to fit must make room for that, or it spills out of its box.
func TestATextCutToFitInAFontWithoutAnEllipsisStillFits(test *testing.T) {
	loaded, err := loadFonts(withBuiltInFonts(test, Fonts{Folders: []string{}}))
	if err != nil {
		test.Fatal(err)
	}
	const size, box = 13, 60
	loaded.faces[faceKey{regularFace, size}] = withoutCharacter{loaded.face(regularFace, size), ellipsis}
	fitted, width := loaded.fitText(nil, strings.Repeat("w", 40), regularFace, size, box)
	if width > box {
		test.Fatalf("%q is %v pixels wide, more than its box of %d", string(fitted), width, box)
	}
}

// withoutCharacter is a face that lacks one character, as a font with a gap does.
type withoutCharacter struct {
	font.Face
	missing rune
}

// GlyphAdvance is the face's, but not found for the missing character.
func (face withoutCharacter) GlyphAdvance(character rune) (fixed.Int26_6, bool) {
	advance, found := face.Face.GlyphAdvance(character)
	return advance, found && character != face.missing
}

// GlyphBounds is the face's, but not found for the missing character.
func (face withoutCharacter) GlyphBounds(character rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	bounds, advance, found := face.Face.GlyphBounds(character)
	return bounds, advance, found && character != face.missing
}

// A family emoji (people joined by zero-width joiners) is kept whole or left out, never cut at
// a joiner.
func TestFittingATextKeepsAJoinedEmojiWhole(test *testing.T) {
	painter := newTestPainter(test)
	family := "👩‍👩‍👧"
	for _, box := range []int{30, 60, 70, 120} {
		cut, _ := painter.fonts.fitText(nil, strings.Repeat(family, 3), textFace, 13, box)
		fitted := string(cut)
		kept := strings.TrimSuffix(fitted, "…")
		if strings.ReplaceAll(kept, family, "") != "" {
			test.Errorf("in %d pixels: %q cuts a family", box, fitted)
		}
	}
}

// A cut never leaves an accent written apart without its letter, nor a letter without its accent.
// The accent is a macron below, which Unicode has no single character for, so it stays apart.
func TestFittingATextKeepsALetterWithItsAccent(test *testing.T) {
	painter := newTestPainter(test)
	text := strings.Repeat("e\u0331", 30)
	for box := 20; box <= 80; box += 3 {
		fitted, _ := painter.fonts.fitText(nil, text, textFace, 13, box)
		kept := fitted[:len(fitted)-1]
		if len(kept)%2 != 0 {
			test.Errorf("in %d pixels the cut left %q", box, string(fitted))
		}
	}
}

// Labels are fitted every frame, so fitting a text into the slice of the frame before allocates
// nothing.
func TestFittingATextAgainIntoTheSameSliceAllocatesNothing(test *testing.T) {
	painter := newTestPainter(test)
	text := strings.Repeat("abcdefghij ", 100)
	fitted, _ := painter.fonts.fitText(nil, text, textFace, 13, 420)
	if allocations := testing.AllocsPerRun(10, func() { fitted, _ = painter.fonts.fitText(fitted[:0], text, textFace, 13, 420) }); allocations != 0 {
		test.Fatalf("fitting a long text again allocated %v times", allocations)
	}
}

// The width fitText gives back is the width the fitted text is drawn at, whether it was cut or
// not: a pill is sized by it without measuring the text again.
func TestFittingATextGivesTheWidthOfWhatItKept(test *testing.T) {
	painter := newTestPainter(test)
	for _, text := range []string{"North Point", strings.Repeat("w", 40), "AVATAR To"} {
		fitted, width := painter.fonts.fitText(nil, text, textFace, 13, 60)
		if drawn := painter.fonts.lineWidth(fitted, textFace, 13); width != drawn {
			test.Errorf("%q: fitting gave %v pixels, the line is %v", string(fitted), width, drawn)
		}
	}
}

// textWidth is a line's width in whole pixels, rounded up as a pill is sized.
func (loaded *fonts) textWidth(text []rune, name faceName, size int) int {
	return int(math.Ceil(float64(loaded.lineWidth(text, name, size))))
}

// sentinel is a glyph every face draws, put after a line to see where painting left the pen.
const sentinel = '|'

// lastQuadLeft is where the last glyph of a line painted at x is drawn, in screen pixels.
func lastQuadLeft(test *testing.T, painter *Painter, text string, x, size float32) float32 {
	test.Helper()
	list := &draw2d.List{}
	list.Text(text, x, 40, size, draw2d.Regular, white)
	quads := paintFrame(painter, list)
	if len(quads) == 0 {
		test.Fatalf("%q drew nothing", text)
	}
	return quads[len(quads)-1].Screen[0]
}

// Painting a line leaves the pen where measuring it says, whatever the line mixes: letters that
// kern, a letter from a system font in the middle of a word, an emoji, an accent written apart, a
// tab and a control character. A label sized by its measure then holds its text exactly, and the
// sentinel after the line is drawn as far from the line's start as the line is wide. The fonts are
// the program's own (the Go fonts, which do not kern) and the system's, which kern when the
// machine has one that does.
func TestPaintingALineLeavesThePenWhereMeasuringSaysItEnds(test *testing.T) {
	painters := []*Painter{newTestPainter(test)}
	if system, err := SystemFonts(); err == nil {
		painter, err := NewPainter(withBuiltInFonts(test, system))
		if err != nil {
			test.Fatal(err)
		}
		painters = append(painters, painter)
	}
	for _, painter := range painters {
		paintsWhereMeasured(test, painter)
	}
}

// paintsWhereMeasured checks, for one painter, that each line leaves the pen where measuring says.
func paintsWhereMeasured(test *testing.T, painter *Painter) {
	const x = 10 // pixels, whole so rounding the start changes nothing
	for _, size := range []float32{13, 26} {
		pixels := int(size)
		alone := lastQuadLeft(test, painter, string(sentinel), x, size)
		for _, text := range []string{"AVATAR To", "AV中Vo", "Te😀To", "Wa\tVe", "café To", "x\x01Vo", "Ти ДА"} {
			line := []rune(text + string(sentinel))
			measured := painter.fonts.lineWidth(line, regularFace, pixels) - painter.fonts.advance(regularFace, pixels, sentinel)
			painted := lastQuadLeft(test, painter, text+string(sentinel), x, size) - alone
			if want := float32(math.Round(float64(x+measured))) - x; painted != want {
				test.Errorf("%q at %v: painting moved the pen %v pixels, measuring says %v", text, size, painted, want)
			}
		}
	}
}

// paintedAtlasAreas paints a line and gives the atlas area each of its quads draws from.
func paintedAtlasAreas(painter *Painter, text string) [][4]float32 {
	painter.quads = painter.quads[:0]
	painter.paintLine([]rune(text), textFace, 13, 0, 20, [4]float32{1, 1, 1, 1})
	areas := make([][4]float32, len(painter.quads))
	for index, quad := range painter.quads {
		areas[index] = quad.Atlas
	}
	return areas
}

// A line keeps its letters' atlas places between frames; once the atlas starts again, empty, they
// are drawn where the atlas now has them, never where they were before.
func TestALineIsDrawnFromWhereTheAtlasNowKeepsItsLetters(test *testing.T) {
	painter := newTestPainter(test)
	painter.frame = rectangle{right: 1000, bottom: 1000}
	paintedAtlasAreas(painter, "ab")
	painter.SetLargestTextureSide(initialAtlasSize / 2) // empties the atlas
	areas := paintedAtlasAreas(painter, "ba")           // b now takes the first place
	for index, character := range "ba" {
		kept := painter.atlas.entries[entryKey{kind: glyphEntry, face: textFace, size: 13, character: character}]
		if areas[index] != rectangleOf(kept.Bounds) {
			test.Errorf("%q is drawn from %v; the atlas keeps it at %v", character, areas[index], kept.Bounds)
		}
	}
}

// A Measurer never draws, so the faces it measures in keep no atlas entries: a long zoom measures
// in hundreds of sizes, and each would otherwise carry its glyphs' entries for nothing.
func TestAMeasurerKeepsNoAtlasEntries(test *testing.T) {
	measurer, err := NewMeasurer(withBuiltInFonts(test, Fonts{Folders: []string{}}))
	if err != nil {
		test.Fatal(err)
	}
	for size := float32(10); size < 20; size++ {
		measurer.MeasureText("North Point", size, 0, 1)
	}
	for key, line := range measurer.fonts.lines {
		if line.placed != nil {
			test.Fatalf("the measured face %v keeps atlas entries", key)
		}
	}
	if len(measurer.fonts.lines) == 0 {
		test.Fatal("measuring kept no faces at all")
	}
}

// A text cut to fit (a notice, a label's pill) joins a letter and an accent written apart as
// painted text does, so the Go fonts draw «é» whole with no system font to lend an accent: a
// notice written "Cafe" and U+0301 is drawn as the same notice written whole.
func TestATextCutToFitJoinsAnAccentToItsLetterAsPaintedTextDoes(test *testing.T) {
	painter, err := NewPainter(withBuiltInFonts(test, Fonts{Folders: []string{}})) // no system font to lend an accent
	if err != nil {
		test.Fatal(err)
	}
	frame := Frame{Width: 800, Height: 600, Scale: 1}
	apart := slices.Clone(painter.Paint(&scene.Overlay{Notices: []scene.Notice{{Text: "Café"}}}, nil, frame))
	whole := painter.Paint(&scene.Overlay{Notices: []scene.Notice{{Text: "Café"}}}, nil, frame)
	if !slices.Equal(apart, whole) {
		test.Errorf("a notice written \"Cafe\\u0301\" is drawn in %d quads unlike \"Café\" in %d: its accent is not joined to its letter",
			len(apart), len(whole))
	}
}

// A character no font has is written as a question mark; in a font that lacks the question mark
// too (testdata/huge-notdef.ttf has only "a"), with no system fonts, it draws nothing and the atlas
// gives it no room. Measuring must agree, or a label's box and a cut text's ellipsis are placed
// for a width the line is not drawn at: characterAt promises a line is as wide as it is drawn.
func TestACharacterThatDrawsNothingIsMeasuredAsTakingNoRoom(test *testing.T) {
	const size = 16
	loaded, err := loadFonts(Fonts{Regular: readFontFile(test, "testdata/huge-notdef.ttf"), Folders: []string{}})
	if err != nil {
		test.Fatal(err)
	}
	atlas, line := newAtlas(), loaded.lineFace(regularFace, size)
	drawn := line.glyph(atlas, loaded, 'a').Advance + line.glyph(atlas, loaded, '?').Advance
	if measured := loaded.lineWidth([]rune("ab"), regularFace, size); measured != drawn {
		test.Errorf("«ab», whose b no font has, is measured %v pixels wide and drawn %v wide", measured, drawn)
	}
}

// longestFuzzedLine is the most characters a fuzzed line keeps, so it ends inside the frame,
// where paintLine draws every glyph.
const longestFuzzedLine = 24

// widthTolerance is how far apart, in pixels, a painted and a measured width may be: the same
// advances, added in another order.
const widthTolerance = 1e-3

// FuzzALineIsPaintedAsWideAsItIsMeasured paints any short line, in every weight, in fonts with gaps
// and no system fonts to fill them: Go's, which draw a missing character as a question mark, and
// testdata/huge-notdef.ttf as the regular one, which has neither and draws it as nothing. Wherever
// a character is drawn from, painting must move the pen as far as measuring says the line is wide.
func FuzzALineIsPaintedAsWideAsItIsMeasured(f *testing.F) {
	for _, seed := range []string{"ab", "a?b", "b\u0301a", "a中a", "…b", "a\U000F0000\u0301", "\tb\x01"} {
		f.Add(seed)
	}
	gaps, err := NewPainter(withBuiltInFonts(f, Fonts{Regular: readFontFile(f, "testdata/huge-notdef.ttf"), Folders: []string{}}))
	if err != nil {
		f.Fatal(err)
	}
	goFonts, err := NewPainter(withBuiltInFonts(f, Fonts{Folders: []string{}}))
	if err != nil {
		f.Fatal(err)
	}
	const size = 16
	f.Fuzz(func(test *testing.T, text string) {
		line := appendRunes(nil, text)
		if len(line) > longestFuzzedLine {
			return
		}
		for _, painter := range []*Painter{gaps, goFonts} {
			painter.frame, painter.quads = rectangle{right: 1000, bottom: 1000}, painter.quads[:0]
			for _, weight := range []draw2d.Weight{draw2d.Regular, draw2d.Medium, draw2d.Bold, draw2d.Mono} {
				face := faceForWeight(weight)
				measured := painter.fonts.lineWidth(line, face, size)
				painted := painter.paintLine(line, face, size, 0, 20, [4]float32{1, 1, 1, 1})
				if math.Abs(float64(painted-measured)) > widthTolerance {
					test.Errorf("%q in weight %v: painting moved the pen %v pixels, measuring says %v", text, weight, painted, measured)
				}
			}
		}
	})
}
