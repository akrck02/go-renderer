package overlay

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/overlay/lucide"
	"github.com/akrck02/go-renderer/scene"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// A glyph too large for the device's atlas is drawn once, found missing, and remembered: later
// frames neither draw it again nor warn again, and the frame allocates nothing for it.
func TestAGlyphThatCannotFitIsTriedOnceAndRemembered(test *testing.T) {
	painter := newTestPainter(test)
	var warnings []error
	painter.Warn = func(problem error) { warnings = append(warnings, problem) }
	painter.SetLargestTextureSide(64)
	var list draw2d.List
	list.Text("W", 0, 150, 120, draw2d.Bold, white)
	overlay, frame := &scene.Overlay{Drawing: &list}, layoutFrame{Width: 800, Height: 600}
	painter.paint(overlay, nil, frame)
	painter.paint(overlay, nil, frame)
	if allocations := framesAllocations(func() { painter.paint(overlay, nil, frame) }); allocations != 0 {
		test.Errorf("%d frames with a glyph that never fits allocated %v times", framesCounted, allocations)
	}
	if len(warnings) != 1 || textQuads(test, painter, &list) != 0 {
		test.Errorf("warned %q; the glyph that does not fit must draw nothing and warn once", warnings)
	}
}

func TestAtlasHoldsTheCommonCharacters(test *testing.T) {
	painter := newTestPainter(test)
	drawCommonCharacters(painter.atlas, painter.fonts, textFace, 13)
	for _, character := range "Aaz09¿¡áéíóúñüÁÉÍÓÚÑ·→" {
		entry := painter.atlas.glyph(painter.fonts, textFace, 13, character)
		if entry.Advance <= 0 || entry.Bounds.Empty() {
			test.Fatalf("%q should be in the atlas: %+v", character, entry)
		}
	}
	if space := painter.atlas.glyph(painter.fonts, textFace, 13, ' '); space.Advance <= 0 || !space.Bounds.Empty() {
		test.Fatalf("a space moves the pen and draws nothing: %+v", space)
	}
}

// BenchmarkDrawingTheCommonCharactersOfAFace is the cold cost of a text face at a new size that
// writes all of commonCharacters: each rasterised and copied into the atlas.
func BenchmarkDrawingTheCommonCharactersOfAFace(benchmark *testing.B) {
	painter := newTestPainter(benchmark)
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for iteration := range benchmark.N {
		if painter.atlas.Size() >= 4096 { // keep inserting into a non-full atlas
			benchmark.StopTimer()
			painter = newTestPainter(benchmark)
			benchmark.StartTimer()
		}
		drawCommonCharacters(painter.atlas, painter.fonts, regularFace, 10+iteration%40)
		// forget the entries so the next iteration rasterises again
		for key := range painter.atlas.entries {
			if key.kind == glyphEntry {
				delete(painter.atlas.entries, key)
			}
		}
	}
	benchmark.ReportMetric(float64(len(commonCharacters())), "glyphs/op")
}

// BenchmarkFindingAGlyph isolates the per-rune font lookup drawable does.
func BenchmarkFindingAGlyph(benchmark *testing.B) {
	painter := newTestPainter(benchmark)
	benchmark.ReportAllocs()
	for index := range benchmark.N {
		painter.fonts.hasGlyph(regularFace, 26, rune('a'+index%26))
	}
}

// The display font is the one chosen, and without one the labels' own font. A monospaced font
// tells them apart: its i is as wide as its M.
func TestTheDisplayFontFallsBackToTheLabelsFont(test *testing.T) {
	plain, err := loadFonts(withBuiltInFonts(test, Fonts{}))
	if err != nil {
		test.Fatal(err)
	}
	if isMonospaced(plain, displayFace) {
		test.Fatal("without a display font, the display face should be the labels' own, proportional font")
	}
	chosen, err := loadFonts(withBuiltInFonts(test, Fonts{Display: gomonobold.TTF}))
	if err != nil {
		test.Fatal(err)
	}
	if !isMonospaced(chosen, displayFace) || isMonospaced(chosen, textFace) {
		test.Fatal("the chosen (monospaced) display font should be the display face, and only it")
	}
}

// isMonospaced tells whether a face's i is as wide as its M.
func isMonospaced(loaded *fonts, name faceName) bool {
	face := loaded.face(name, 14)
	narrow, _ := face.GlyphAdvance('i')
	wide, _ := face.GlyphAdvance('M')
	return narrow == wide
}

// collectionOf joins single fonts into one collection file (.ttc), as a desktop's CJK fonts come:
// a header with where each font's table directory is, the directories, then every table, each
// on a four-byte boundary, their offsets counted from the start of the file.
func collectionOf(fonts ...[]byte) []byte {
	const headerSize, recordSize, offsetSize = 12, 16, 4
	directoriesStart := headerSize + offsetSize*len(fonts)
	collection := make([]byte, directoriesStart)
	copy(collection, collectionTag)
	binary.BigEndian.PutUint32(collection[4:], 0x00010000) // version 1
	binary.BigEndian.PutUint32(collection[8:], uint32(len(fonts)))
	for _, font := range fonts {
		collection = append(collection, font[:headerSize+recordSize*int(binary.BigEndian.Uint16(font[4:6]))]...)
	}
	directory := directoriesStart
	for index, font := range fonts {
		binary.BigEndian.PutUint32(collection[headerSize+offsetSize*index:], uint32(directory))
		tables := int(binary.BigEndian.Uint16(font[4:6]))
		for table := range tables {
			record := headerSize + recordSize*table
			offset, length := binary.BigEndian.Uint32(font[record+8:]), binary.BigEndian.Uint32(font[record+12:])
			for len(collection)%4 != 0 {
				collection = append(collection, 0)
			}
			binary.BigEndian.PutUint32(collection[directory+record+8:], uint32(len(collection)))
			collection = append(collection, font[offset:offset+length]...)
		}
		directory += headerSize + recordSize*tables
	}
	return collection
}

// fullName is the full name a face's font gives itself ("Go Mono").
func fullName(test *testing.T, loaded *fonts, name faceName) string {
	full, err := loaded.parsed[name].Name(nil, sfnt.NameIDFull)
	if err != nil {
		test.Fatal(err)
	}
	return full
}

// A collection (.ttc) is read, and each face drawn with the font of it that was meant: its first,
// unless fontconfig named another by its place.
func TestAFontOfACollectionIsDrawnWith(test *testing.T) {
	collection := collectionOf(goregular.TTF, gomono.TTF)
	loaded, err := loadFonts(withBuiltInFonts(test, Fonts{Regular: collection, Mono: collection, monoIndex: 1, Folders: []string{}}))
	if err != nil {
		test.Fatal(err)
	}
	if regular, mono := fullName(test, loaded, regularFace), fullName(test, loaded, monoFace); regular != "Go Regular" || mono != "Go Mono" {
		test.Fatalf("the regular face is %q and the mono face %q", regular, mono)
	}
}

// A bold that is another font of the regular's own collection is that font, not a made-up bold.
func TestABoldInTheRegularsCollectionIsNotMadeUp(test *testing.T) {
	collection := collectionOf(goregular.TTF, gomono.TTF)
	loaded, err := loadFonts(withBuiltInFonts(test, Fonts{Regular: collection, Bold: collection, boldIndex: 1, Folders: []string{}}))
	if err != nil {
		test.Fatal(err)
	}
	if loaded.boldMadeUp || !strings.Contains(fullName(test, loaded, strongFace), "Mono") {
		test.Fatal("the bold was made up from the regular, not read from its own place")
	}
}

// The Go fonts have no kerning pairs, so lines in them never ask the font about a pair of letters.
func TestTheGoFontsAreKnownNotToKern(test *testing.T) {
	if hasKerning(fontSource{data: goregular.TTF}) {
		test.Fatal("Go Regular was taken to have kerning pairs")
	}
	loaded, err := loadFonts(withBuiltInFonts(test, Fonts{Regular: goregular.TTF, Folders: []string{}}))
	if err != nil {
		test.Fatal(err)
	}
	if loaded.kerningFaces.has(regularFace) {
		test.Fatal("the regular face in Go Regular is marked as kerning")
	}
}

// A font that kerns («AV» closer) is known to, so its pairs are still asked for.
func TestASystemFontWithKerningIsKnownToKern(test *testing.T) {
	fonts, err := SystemFonts()
	if err != nil {
		test.Skip("no system font to try kerning with")
	}
	loaded, err := loadFonts(withBuiltInFonts(test, fonts))
	if err != nil {
		test.Fatal(err)
	}
	if loaded.face(regularFace, 40).Kern('A', 'V') == 0 {
		test.Skip("the system font has no kerning for «AV»")
	}
	if !loaded.kerningFaces.has(regularFace) {
		test.Fatal("a font that kerns «AV» is marked as not kerning")
	}
}

// A file too short to hold a table directory is taken to kern: asking costs time, never a pair.
func TestAFontFileWithoutADirectoryIsTakenToKern(test *testing.T) {
	for _, data := range [][]byte{nil, make([]byte, 11), {0, 1, 0, 0, 0, 9, 0, 0, 0, 0, 0, 0}} {
		if !hasKerning(fontSource{data: data}) {
			test.Errorf("%v was taken to have no kerning", data)
		}
	}
}

// In a collection each font has its own table directory, found through the collection's header;
// a header too short to hold the one asked for is taken to kern.
func TestAFontOfACollectionIsReadFromItsOwnDirectory(test *testing.T) {
	collection := make([]byte, 16)
	copy(collection, collectionTag)
	collection[11] = 1 // one font
	collection[15] = 40
	if offset, found := directoryOf(fontSource{data: collection}); !found || offset != 40 {
		test.Fatalf("the first font's directory is at %d (found %v), not 40", offset, found)
	}
	if _, found := directoryOf(fontSource{data: collection, index: 1}); found {
		test.Fatal("a second font the header has no room for was found")
	}
	if hasKerning(fontSource{data: collection}) != true {
		test.Fatal("a directory past the end of the file was read as having no kerning")
	}
	binary.BigEndian.PutUint32(collection[12:], 0xFFFFFFF0) // as an int of 32 bits, 16 bytes before the file
	if hasKerning(fontSource{data: collection}) != true {
		test.Fatal("a directory 4 GB into the file was read as having no kerning")
	}
}

func TestALineOfTextIsAsTallAsABrowserMakesIt(test *testing.T) {
	loaded, err := loadFonts(withBuiltInFonts(test, Fonts{}))
	if err != nil {
		test.Fatal(err)
	}
	for _, size := range []int{13, 14, 17, 19, 34} {
		exact, err := loaded.parsed[regularFace].Metrics(nil, fixed.I(size), font.HintingNone)
		if err != nil {
			test.Fatal(err)
		}
		measured := loaded.metrics(regularFace, size)
		wantAscent, wantDescent := math.Round(float64(exact.Ascent)/64), math.Round(float64(exact.Descent)/64)
		if float64(measured.ascent) != wantAscent || float64(measured.descent) != wantDescent {
			test.Errorf("at %d px the ascent and descent are %v and %v, not the font's own rounded: %v and %v",
				size, measured.ascent, measured.descent, wantAscent, wantDescent)
		}
	}
}

// A program's Fonts.Icons replaces the built-in Lucide: the cut icon font, given there, holds the
// icons of SmallIcons and lacks the others, whatever the build carries.
func TestTheIconsAProgramGivesReplaceTheBuiltInOnes(test *testing.T) {
	loaded, err := loadFonts(withBuiltInFonts(test, Fonts{Regular: readFontFile(test, "smallfonts/Go-Regular.ttf"), Icons: readFontFile(test, "lucide/lucide-small.ttf")}))
	if err != nil {
		test.Fatal(err)
	}
	icons := loaded.face(iconFace, 16)
	kept, _ := lucide.Codepoint("anchor")
	if _, own := ownAdvance(icons, kept); !own {
		test.Error("the given icon font does not draw anchor, one of SmallIcons")
	}
	left, found := lucide.Codepoint("bike")
	if _, own := ownAdvance(icons, left); found && own {
		test.Error("the icons drew bike, which the given font lacks: the built-in font was used")
	}
}

// A program can draw text in its own fonts, and codes in a monospaced one.
func TestTextCanUseAProgramsFontsAndAMonospacedOneForCodes(test *testing.T) {
	measurer, err := NewMeasurer(withBuiltInFonts(test, Fonts{}))
	if err != nil {
		test.Fatal(err)
	}
	narrow := measurer.MeasureText("iiii", 14, draw2d.Mono, 1)
	wide := measurer.MeasureText("MMMM", 14, draw2d.Mono, 1)
	if narrow.Width != wide.Width {
		test.Errorf("monospaced codes: iiii %v wide, MMMM %v", narrow.Width, wide.Width)
	}
	chosen, err := NewMeasurer(withBuiltInFonts(test, Fonts{Regular: gomonobold.TTF}))
	if err != nil {
		test.Fatal(err)
	}
	if text := chosen.MeasureText("iiii", 14, draw2d.Regular, 1); text.Width != narrow.Width {
		test.Errorf("the chosen regular font draws the text: %v, want %v", text.Width, narrow.Width)
	}
}

// Each painter's icon font answers for itself: a painter given a part of Lucide that lacks an icon
// does not stop a later painter, given the whole of it, from drawing that icon.
func TestEachPaintersIconFontAnswersForItself(test *testing.T) {
	if quads, _ := paintedIcon(test, "lucide/lucide-small.ttf", "ship"); quads >= mustDrawnIconQuads(test) {
		test.Fatalf("the cut font drew the ship (%d quads)", quads)
	}
	if quads, warnings := paintedIcon(test, "lucide/lucide.ttf", "ship"); quads != mustDrawnIconQuads(test) || len(warnings) != 0 {
		test.Errorf("after a painter whose font lacks it, the whole Lucide drew the ship in %d quads and warned %q", quads, warnings)
	}
}

// mustDrawnIconQuads is how many quads a label of one icon the font has takes: an anchor's.
func mustDrawnIconQuads(test *testing.T) int {
	test.Helper()
	quads, warnings := paintedIcon(test, "lucide/lucide.ttf", "anchor")
	if len(warnings) != 0 {
		test.Fatalf("the whole Lucide warned about the anchor: %q", warnings)
	}
	return quads
}

// commonCharacters are the characters of most interface text, which the cut fonts of the
// smallfonts tag keep: ASCII, Latin-1, and the arrows, dashes, ellipsis, euro and bullet.
func commonCharacters() []rune {
	var characters []rune
	for character := rune(0x20); character <= 0x7e; character++ {
		characters = append(characters, character)
	}
	for character := rune(0xa1); character <= 0xff; character++ {
		characters = append(characters, character)
	}
	return append(characters, '→', '←', '↑', '↓', '…', '–', '—', '€', '•')
}

// drawCommonCharacters draws commonCharacters of a face at a size into the atlas.
func drawCommonCharacters(atlas *Atlas, loaded *fonts, name faceName, size int) {
	for _, character := range commonCharacters() {
		atlas.glyph(loaded, name, size, character)
	}
}

// readFontFile reads a font of the repository for a test, which then gives it in Fonts.
func readFontFile(test testing.TB, path string) []byte {
	test.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	return data
}

// The troubleshooting chapter promises that searching it for a code finds the code. A font given
// in Fonts that is no font fails NewPainter with overlay.font-not-read, and its text goes on with
// the code of the internal reader underneath (fontfiles.not-a-font). A person reads both and
// searches for either; the rules' guard passes over the second, as a code in an unexported name,
// on the belief that it never leaves its package.
func TestEveryCodeABadFontsErrorPrintsIsOnTheTroubleshootingPage(test *testing.T) {
	_, failed := NewPainter(Fonts{Regular: []byte("not a font at all")})
	if failed == nil {
		test.Fatal("a Regular that is no font was read")
	}
	pages, err := filepath.Glob("../docs/7-troubleshooting/*.md")
	if err != nil || len(pages) == 0 {
		test.Fatalf("no troubleshooting pages: %v", err)
	}
	var chapter strings.Builder
	for _, page := range pages {
		content, err := os.ReadFile(page)
		if err != nil {
			test.Fatal(err)
		}
		chapter.Write(content)
	}
	for _, code := range regexp.MustCompile(`\b[a-z0-9]+\.[a-z0-9]+(?:-[a-z0-9]+)+\b`).FindAllString(failed.Error(), -1) {
		if !strings.Contains(chapter.String(), code) {
			test.Errorf("the error %q prints %s, which the troubleshooting chapter does not name", failed, code)
		}
	}
}

// A font that cannot be read is named as the program gave it, by its field of Fonts, so the error
// says which file to look at rather than a number of the painter's own.
func TestAFontThatCannotBeReadIsNamedByItsFieldOfFonts(test *testing.T) {
	_, err := NewPainter(Fonts{Regular: []byte("not a font at all")})
	if err == nil || !strings.Contains(err.Error(), "Fonts.Regular") {
		test.Errorf("a Regular that is no font gave %v; want it named Fonts.Regular", err)
	}
}
