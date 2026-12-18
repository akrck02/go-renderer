package overlay

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

func TestMeasuredTextIsPaintedText(test *testing.T) {
	measurer, err := NewMeasurer(withBuiltInFonts(test, Fonts{}))
	if err != nil {
		test.Fatal(err)
	}
	for _, scale := range []float32{1, 2} {
		for _, weight := range []draw2d.Weight{draw2d.Regular, draw2d.Medium, draw2d.Bold} {
			text := "Faro del Norte · 18 mn"
			metrics := measurer.MeasureText(text, 13, weight, scale)
			var list draw2d.List
			list.Text(text, 10, 30, 13, weight, white)
			bounds := covered(paintList(test, &list, scale))
			painted := (bounds[2] - bounds[0]) / scale
			// the painted ink is a little narrower than the advances (side bearings), never wider
			if painted > metrics.Width+1 || painted < metrics.Width-3 {
				test.Fatalf("scale %v weight %v: measured %.1f, painted %.1f", scale, weight, metrics.Width, painted)
			}
			if metrics.Ascent <= 0 || metrics.Descent <= 0 {
				test.Fatalf("a line has an ascent and a descent: %+v", metrics)
			}
		}
	}
}

func TestTextAtASecondSizeIsDrawnAtThatSize(test *testing.T) {
	painter := newTestPainter(test)
	height := func(size float32) float32 {
		var list draw2d.List
		list.Text("H", 10, 50, size, draw2d.Regular, white)
		quads := paintFrame(painter, &list)
		if len(quads) != 1 {
			test.Fatalf("an H at %v is %d quads", size, len(quads))
		}
		return quads[0].Screen[3] - quads[0].Screen[1]
	}
	small, large := height(14), height(28)
	if large < small*1.8 || large > small*2.2 {
		test.Fatalf("an H is %v pixels tall at 14 and %v at 28; want about twice", small, large)
	}
}

// BenchmarkPaintingALineOfText is painting one 12-character line: per rune a glyph presence
// check through the font (drawable), an atlas map lookup and a quad.
func BenchmarkPaintingALineOfText(benchmark *testing.B) {
	painter := newTestPainter(benchmark)
	command := draw2d.Command{Kind: draw2d.TextKind, Text: "North Point!", Size: 13, Baseline: 30, Fill: applicationInk}
	painter.paintText(&command, 2)
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for range benchmark.N {
		painter.quads = painter.quads[:0]
		painter.paintText(&command, 2)
	}
}

// paintedLineOfSize paints "Hi" at a size and gives its quads.
func paintedLineOfSize(test *testing.T, size float32) []Quad {
	test.Helper()
	list := &draw2d.List{}
	list.Text("Hi", 100, 100, size, draw2d.Regular, white)
	return paintList(test, list, 1)
}

// A very large size measures a large line, not a negative one: at a million pixels the font's
// fixed-point numbers (26.6, 32 bits) overflow, and the width and ascent come out negative.
// Painting it allocates about 22 GB over a minute before the atlas refuses it.
func TestAHugeSizeMeasuresALargeLineNotANegativeOne(test *testing.T) {
	measurer, err := NewMeasurer(withBuiltInFonts(test, Fonts{}))
	if err != nil {
		test.Fatal(err)
	}
	if metrics := measurer.MeasureText("Hi", 1e6, draw2d.Regular, 1); metrics.Width <= 0 || metrics.Ascent <= 0 {
		test.Errorf("size 1e6 measures %+v", metrics)
	}
}

// Text of size 0, or of a size that is not a number, endless, or below 0, draws and measures
// nothing: a layout that places it after other text must not leave a gap for it, and rounded as an
// integer such a size was a pixel tall.
func TestTextOfNoRealSizeDrawsAndMeasuresNothing(test *testing.T) {
	measurer, err := NewMeasurer(withBuiltInFonts(test, Fonts{}))
	if err != nil {
		test.Fatal(err)
	}
	for _, size := range []float32{0, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)), -5} {
		if painted := paintedLineOfSize(test, size); len(painted) != 0 {
			test.Errorf("size %v painted %d quads", size, len(painted))
		}
		if metrics := measurer.MeasureText("Hi", size, draw2d.Regular, 1); metrics != (draw2d.TextMetrics{}) {
			test.Errorf("size %v measures %+v", size, metrics)
		}
	}
}

// Text far larger than largestGlyphSize is drawn as large as it is asked, from a glyph no larger
// than that: its letter H stands about as tall as its capital height, and the atlas keeps its
// first side; its measure grows with its size, as a smaller one's does.
func TestHugeTextIsDrawnFullSizeFromAGlyphOfBoundedSize(test *testing.T) {
	const size = 10000
	painter := newTestPainter(test)
	firstSide := painter.atlas.Image.Rect.Dx()
	list := &draw2d.List{}
	list.Text("H", 0, size, size, draw2d.Regular, white)
	quads := painter.paint(&scene.Overlay{Drawing: list}, nil, layoutFrame{Width: 800, Height: 600, Scale: 1})
	if len(quads) != 1 {
		test.Fatalf("one letter drew %d quads", len(quads))
	}
	if tall := quads[0].Screen[3] - quads[0].Screen[1]; tall < 0.6*size || tall > size {
		test.Errorf("an H of size %v stands %v tall", size, tall)
	}
	if side := painter.atlas.Image.Rect.Dx(); side != firstSide {
		test.Errorf("the atlas grew from %d to %d pixels a side", firstSide, side)
	}
	measurer, err := NewMeasurer(withBuiltInFonts(test, Fonts{}))
	if err != nil {
		test.Fatal(err)
	}
	small, huge := measurer.MeasureText("Hi", 100, draw2d.Regular, 1), measurer.MeasureText("Hi", 1e6, draw2d.Regular, 1)
	if ratio := huge.Width / small.Width; ratio < 9000 || ratio > 11000 {
		test.Errorf("a million pixels measures %v wide, %v times a hundred's", huge.Width, ratio)
	}
}

// A measurer given the fonts the painter draws with says the painter has an icon only when the
// painter can draw it: an interface that lays a button out by HasIcon would otherwise keep room
// for an icon that never shows. Its comment in package lucide's test says as much: an icon
// HasIcon offers must draw something.
func TestAMeasurerHasOnlyTheIconsItsIconFontDraws(test *testing.T) {
	measurer, err := NewMeasurer(withBuiltInFonts(test, Fonts{Regular: readFontFile(test, "smallfonts/Go-Regular.ttf"), Icons: readFontFile(test, "lucide/lucide-small.ttf")}))
	if err != nil {
		test.Fatal(err)
	}
	if !measurer.HasIcon("anchor") {
		test.Error("the measurer has no anchor, which its icon font draws")
	}
	if measurer.HasIcon("ship") {
		test.Error("the measurer has the ship, which its icon font cannot draw")
	}
}

// paintedHeadline paints a line at a size on a frame large enough to hold it, and gives its quads.
func paintedHeadline(test *testing.T, text string, size float32) []Quad {
	test.Helper()
	painter := newTestPainter(test)
	return paintAt(painter, text, size)
}

// paintAt paints a text at a size on a frame large enough for it, and returns its quads.
func paintAt(painter *Painter, text string, size float32) []Quad {
	list := &draw2d.List{}
	list.Text(text, 10, 1100, size, draw2d.Regular, white)
	return painter.paint(&scene.Overlay{Drawing: list}, nil, layoutFrame{Width: 3000, Height: 1400, Scale: 1})
}

// An emoji in a headline above 256 pixels is drawn, stretched as the letters are, as wide as it is
// measured: a 512-pixel 😀 is about 639 pixels wide. It was drawn before huge text was stretched;
// now it measures its width and draws nothing. It needs an installed colour emoji font, whose
// picture fills its advance; without one the emoji is a question mark
// (TestAHugeEmojiIsPaintedAsMeasuredWithoutSystemFonts).
func TestAnEmojiAboveTheLargestGlyphSizeIsDrawn(test *testing.T) {
	measurer, err := NewMeasurer(withBuiltInFonts(test, Fonts{}))
	if err != nil {
		test.Fatal(err)
	}
	if _, coloured := measurer.fonts.colourFor(textFace, largestGlyphSize, grinningFace, presentedAsEmoji); !coloured {
		test.Skip("no installed colour emoji font draws 😀")
	}
	for _, size := range []float32{257, 512, 1024} {
		quads := paintedHeadline(test, "😀", size)
		measured := measurer.MeasureText("😀", size, draw2d.Regular, 1).Width
		if len(quads) != 1 {
			test.Errorf("a %v px emoji drew %d quads", size, len(quads))
			continue
		}
		if painted := quads[0].Screen[2] - quads[0].Screen[0]; abs(painted-measured) > 2 {
			test.Errorf("a %v px emoji is painted %v wide and measured %v", size, painted, measured)
		}
	}
}

// grinningFace is 😀, an emoji every colour emoji font has.
const grinningFace = 0x1F600

// Letters and marks above 256 pixels are painted as wide as they are measured, give or take their
// side bearings as at 256: the ratio of painted to measured width stays the same.
func TestStretchedLettersAndMarksKeepTheirMeasure(test *testing.T) {
	measurer, err := NewMeasurer(withBuiltInFonts(test, Fonts{}))
	if err != nil {
		test.Fatal(err)
	}
	for _, text := range []string{"Hi", "éa", "AV"} {
		bounds := covered(paintedHeadline(test, text, 256))
		atLargest := (bounds[2] - bounds[0]) / measurer.MeasureText(text, 256, draw2d.Regular, 1).Width
		for _, size := range []float32{257, 512, 1024} {
			bounds := covered(paintedHeadline(test, text, size))
			ratio := (bounds[2] - bounds[0]) / measurer.MeasureText(text, size, draw2d.Regular, 1).Width
			if abs(ratio-atLargest) > 0.01 {
				test.Errorf("%q at %v px is painted %.3f of its measure; at 256 px, %.3f", text, size, ratio, atLargest)
			}
		}
	}
}

// fontlessFonts are the program's own fonts with no system fonts to fall back on, as on a bare CI
// runner or in a container: the other tests draw with whatever fonts the machine has installed.
func fontlessFonts(test *testing.T) Fonts {
	return Fonts{Folders: []string{test.TempDir()}}
}

// An accent written apart from its letter is drawn over it with the Go fonts alone: they hold
// «é» whole. Without a system font to draw the combining acute with, "é" draws a bare «e»
// and the accent is lost, and TestADecomposedAccentIsDrawnOverItsLetter fails.
func TestADecomposedAccentIsDrawnWithoutSystemFonts(test *testing.T) {
	painter, err := NewPainter(withBuiltInFonts(test, fontlessFonts(test)))
	if err != nil {
		test.Fatal(err)
	}
	decomposed, whole := &draw2d.List{}, &draw2d.List{}
	decomposed.Text("é", 10, 20, 13, draw2d.Regular, white)
	whole.Text("é", 10, 20, 13, draw2d.Regular, white)
	bare := &draw2d.List{}
	bare.Text("e", 10, 20, 13, draw2d.Regular, white)
	drawn := paintFrame(painter, decomposed)
	if inkTop(drawn) >= inkTop(paintFrame(painter, bare)) {
		test.Fatalf("\"e\\u0301\" drew %d quads reaching y %v, no higher than a bare «e»: the accent is lost (whole «é» reaches %v)",
			len(drawn), inkTop(drawn), inkTop(paintFrame(painter, whole)))
	}
}

// inkTop is the highest point the quads reach, in screen pixels (y grows downwards).
func inkTop(quads []Quad) float32 {
	top := float32(1e9)
	for _, quad := range quads {
		top = min(top, quad.Screen[1])
	}
	return top
}

// An emoji above the largest glyph size, on a machine with no emoji font, is drawn as the question
// mark it is measured as: the letter after it starts where it would after a «?», at every size.
// (Its quad is the question mark's ink, narrower than its advance; only a colour emoji's picture
// fills its advance, as TestAnEmojiAboveTheLargestGlyphSizeIsDrawn checks where one is installed.)
func TestAHugeEmojiIsPaintedAsMeasuredWithoutSystemFonts(test *testing.T) {
	fonts := fontlessFonts(test)
	painter, err := NewPainter(withBuiltInFonts(test, fonts))
	if err != nil {
		test.Fatal(err)
	}
	measurer, err := NewMeasurer(withBuiltInFonts(test, fonts))
	if err != nil {
		test.Fatal(err)
	}
	for _, size := range []float32{257, 512, 1024} {
		emoji, question := paintAt(painter, "😀I", size), paintAt(painter, "?I", size)
		if len(emoji) != 2 || len(question) != 2 {
			test.Errorf("at %v px «😀I» drew %d quads and «?I» %d, want 2 each", size, len(emoji), len(question))
			continue
		}
		if emoji[1].Screen != question[1].Screen {
			test.Errorf("at %v px the letter after the emoji is at %v, after a «?» at %v", size, emoji[1].Screen, question[1].Screen)
		}
		measured, asQuestion := measurer.MeasureText("😀", size, draw2d.Regular, 1).Width, measurer.MeasureText("?", size, draw2d.Regular, 1).Width
		if measured != asQuestion {
			test.Errorf("at %v px the emoji is measured %v wide, the «?» it is drawn as %v", size, measured, asQuestion)
		}
	}
}

// A line of text that runs far past the frame's edge (a long log line, a pasted file) paints
// quads only for what the frame shows: an 800-pixel frame holds a few hundred letters a line.
// Every letter becomes a quad wherever it lands, so 100,000 letters make 87,500 quads (spaces make none), and an
// 8 MB line 7.3 million (1.4 GB, 1.3 s a frame, out of memory with 3 GB).
func TestALineFarPastTheFrameOnlyPaintsWhatTheFrameShows(test *testing.T) {
	const letters = 100_000
	const mostQuadsOnALine = 2000 // far more than 800 pixels hold at 20 pixels a letter's height
	drawing := &draw2d.List{}
	drawing.Text(strings.Repeat("harbour ", letters/8), 10, 300, 20, draw2d.Regular, draw2d.MustHex("#ffffff"))
	painter := newTestPainter(test)
	if quads := painter.paint(&scene.Overlay{Drawing: drawing}, nil, testFrame()); len(quads) > mostQuadsOnALine {
		test.Errorf("a line of %d letters in an 800-pixel frame paints %d quads, want at most %d", letters, len(quads), mostQuadsOnALine)
	}
}

// Lines that start outside the frame (above it, below it, right of it) paint nothing, while one
// whose letters reach into it, even stretched past the largest glyph size, keeps them.
func TestOnlyTextThatReachesTheFramePaints(test *testing.T) {
	cases := []struct {
		name           string
		left, baseline float32
		size           float32
		visible        bool
	}{
		{"above", 10, -100, 20, false},
		{"below", 10, 5000, 20, false},
		{"right", 5000, 300, 20, false},
		{"in", 10, 300, 20, true},
		{"rising from below", 10, 900, 600, true},
	}
	painter := newTestPainter(test)
	for _, line := range cases {
		drawing := &draw2d.List{}
		drawing.Text("harbour", line.left, line.baseline, line.size, draw2d.Regular, draw2d.MustHex("#ffffff"))
		quads := painter.paint(&scene.Overlay{Drawing: drawing}, nil, testFrame())
		if (len(quads) > 0) != line.visible {
			test.Errorf("a line %s the frame paints %d quads, want visible %t", line.name, len(quads), line.visible)
		}
	}
}

// Marks typed out of Unicode's order, or past a mark with no composed letter, still compose with
// their letter as NFC composes them: appendRunes promises that "a letter and an accent written
// apart are appended as one character when Unicode has it", and NFC reorders a mark below typed
// after one above (as some keyboards type ệ), composes past a mark it cannot compose, and splits
// a letter written whole (é) to put a mark typed after it among its own; a kept mark of the
// same class blocks the next, and a spacing mark (a Bengali vowel sign) joins even the first letter.
// Done again in a kept slice, it allocates nothing, as every frame does it.
func TestMarksOutOfOrderComposeAsUnicodeHasThem(test *testing.T) {
	cases := []struct {
		text string
		want []rune
	}{
		{"e\u0302\u0323", []rune{0x1EC7}},              // circumflex, then dot below: NFC gives ệ
		{"e\u0331\u0301", []rune{0x00E9, 0x0331}},      // macron below has no composed e, the acute does
		{"\u00E9\u0323", []rune{0x1EB9, 0x0301}},       // é written whole, then dot below: ẹ and the acute
		{"e\u0346\u0301", []rune{'e', 0x0346, 0x0301}}, // a bridge above, kept, blocks the acute of its class
		{"\u09C7\u09BE", []rune{0x09CB}},               // the text's first letter takes a spacing mark too: Bengali o
	}
	for _, testCase := range cases {
		if got := appendRunes(nil, testCase.text); !slices.Equal(got, testCase.want) {
			test.Errorf("%+q is appended as %U, want %U as NFC writes it", testCase.text, got, testCase.want)
		}
	}
	kept := appendRunes(nil, "e\u0302\u0323 e\u0331\u0301 \u00EA\u0323")
	if allocations := testing.AllocsPerRun(10, func() { kept = appendRunes(kept[:0], "e\u0302\u0323 e\u0331\u0301 \u00EA\u0323") }); allocations != 0 {
		test.Errorf("ordering and composing marks again in a kept slice allocates %v times, want 0", allocations)
	}
}

// A mark typed after a letter already written whole composes as NFC composes it: the Windows
// Vietnamese keyboard types «ê» whole and the dot below apart, and Unicode has «ệ». NFC first
// takes «ê» apart into «e» and a circumflex, so the dot below goes before the circumflex and both
// join; composing «ê» with the dot below directly finds no character, as Unicode writes «ệ» from
// «ẹ» and a circumflex.
func TestAMarkAfterALetterWrittenWholeComposesAsNFCDoes(test *testing.T) {
	cases := []struct {
		text string
		want []rune
	}{
		{"ệ", []rune{0x1EC7}},          // ê, then dot below: NFC gives ệ
		{"ậ", []rune{0x1EAD}},          // â, then dot below: NFC gives ậ
		{"ệ̀", []rune{0x1EC7, 0x0300}}, // ê, grave, dot below: NFC gives ệ and the grave
	}
	for _, testCase := range cases {
		if got := appendRunes(nil, testCase.text); !slices.Equal(got, testCase.want) {
			test.Errorf("%+q is appended as %U, want %U as NFC writes it", testCase.text, got, testCase.want)
		}
	}
}

// An accent written apart from a letter Unicode has no character for with it («x» and an acute)
// is drawn over its letter, not beside it. The Go fonts have no combining acute, so this needs a
// system font that has one; a letter that has a character with its accent («é») is drawn whole
// (TestADecomposedAccentIsDrawnWithoutSystemFonts).
func TestADecomposedAccentIsDrawnOverItsLetter(test *testing.T) {
	painter := newTestPainter(test)
	if !painter.fonts.hasGlyph(textFace, 13, combiningAcute) {
		test.Skip("no installed font has a combining acute to draw over a letter")
	}
	list := &draw2d.List{}
	list.Text("x\u0301", 10, 20, 13, draw2d.Regular, white)
	quads := paintFrame(painter, list)
	if len(quads) != 2 {
		test.Fatalf("\"x\" and its accent drew %d quads, want 2", len(quads))
	}
	letter, accent := quads[0].Screen, quads[1].Screen
	const slack = 1 // pixels: the accent's ink is rounded to whole pixels on its own
	if accent[0] < letter[0]-slack || accent[2] > letter[2]+slack {
		test.Fatalf("the accent spans %v..%v, outside its letter's %v..%v", accent[0], accent[2], letter[0], letter[2])
	}
}

// combiningAcute is U+0301, an acute accent written apart from its letter.
const combiningAcute = 0x0301

// An empty text draws nothing, and an empty notice makes no pill.
func TestAnEmptyTextDrawsNothing(test *testing.T) {
	painter := newTestPainter(test)
	list := &draw2d.List{}
	list.Text("", 10, 20, 13, draw2d.Regular, white)
	if quads := paintFrame(painter, list); len(quads) != 0 {
		test.Fatalf("an empty text drew %d quads", len(quads))
	}
	notice := &scene.Overlay{Notices: []scene.Notice{{}}}
	if quads := painter.paint(notice, nil, layoutFrame{Width: 800, Height: 600, Scale: 1}); len(quads) != 0 {
		test.Fatalf("an empty notice drew %d quads", len(quads))
	}
}

// An interface lays itself out every frame, so measuring a text it measured before allocates
// nothing, in any script, weight or scale it uses.
func TestMeasuringTextAgainAllocatesNothing(test *testing.T) {
	measurer, err := NewMeasurer(withBuiltInFonts(test, Fonts{}))
	if err != nil {
		test.Fatal(err)
	}
	texts := []string{"Harbour", "Café", "Café", "a longer line of interface text", "Ελληνικά"}
	measure := func() {
		for _, text := range texts {
			measurer.MeasureText(text, 14, draw2d.Regular, 2)
			measurer.MeasureText(text, 16, draw2d.Bold, 1)
		}
	}
	measure()
	if allocations := testing.AllocsPerRun(10, measure); allocations != 0 {
		test.Errorf("measuring the same texts again allocated %v times", allocations)
	}
}

// A text scrolled far to the left of the frame (a long line in a panel scrolled sideways) shows
// nothing, so it costs nothing either: its letters only move the pen, as the frame's right edge
// stops the line for the same reason.
func TestALineWhollyLeftOfTheFrameMakesNoQuads(test *testing.T) {
	var list draw2d.List
	list.Text(strings.Repeat("harbour ", 2000), -1_000_000, 100, 16, draw2d.Regular, white)
	if quads, _ := paintWithSnapshots(test, &list, 1); len(quads) != 0 {
		test.Fatalf("a line that ends left of the frame shows nothing, yet made %d quads", len(quads))
	}
}

// A line scrolled partly off the left draws the letters it still shows exactly where they were:
// the letters skipped only move the pen, by as much as drawing them would. Stretched text (larger
// than the atlas draws) is skipped by where it lands after stretching: scrolled far, a letter
// left of the frame before stretching may land inside it.
func TestALineScrolledPartlyLeftDrawsItsShownLettersInPlace(test *testing.T) {
	cases := []struct{ size, scrolled, width float32 }{{16, 400, 400}, {512, 2000, 600}} // pixels
	for _, each := range cases {
		inPlace := quadsWithin(test, each.size, 0, each.scrolled, each.scrolled+each.width)
		moved := quadsWithin(test, each.size, -each.scrolled, 0, each.width)
		if len(moved) == 0 || len(moved) != len(inPlace) {
			test.Fatalf("at size %v, %d quads scrolled and %d in place, want the same, some", each.size, len(moved), len(inPlace))
		}
		for index := range moved {
			for corner := range moved[index] {
				if math.Abs(float64(moved[index][corner]-inPlace[index][corner])) > 0.01 {
					test.Fatalf("at size %v, quad %d is at %v scrolled, want %v", each.size, index, moved[index], inPlace[index])
				}
			}
		}
	}
}

// quadsWithin paints a long line from pen and gives back the screen corners of its quads that lie
// between left and right, all moved so left is 0.
func quadsWithin(test *testing.T, size, pen, left, right float32) [][4]float32 {
	var list draw2d.List
	list.Text(strings.Repeat("harbour ", 200), pen, 100, size, draw2d.Regular, white)
	quads, _ := paintWithSnapshots(test, &list, 1)
	var within [][4]float32
	for _, quad := range quads {
		if quad.Screen[0] >= left && quad.Screen[2] <= right {
			within = append(within, [4]float32{quad.Screen[0] - left, quad.Screen[1], quad.Screen[2] - left, quad.Screen[3]})
		}
	}
	return within
}

// A density of 0 or less is no density given: a text is measured as at 1, not as nothing.
func TestATextMeasuredAtNoDensityIsMeasuredAtOne(test *testing.T) {
	measurer, err := NewMeasurer(withBuiltInFonts(test, Fonts{}))
	if err != nil {
		test.Fatal(err)
	}
	atOne := measurer.MeasureText("Harbour", 16, draw2d.Regular, 1)
	for _, scale := range []float32{0, -1} {
		if got := measurer.MeasureText("Harbour", 16, draw2d.Regular, scale); got != atOne || got.Width == 0 {
			test.Errorf("at a density of %v: %+v, want %+v as at 1", scale, got, atOne)
		}
	}
}
