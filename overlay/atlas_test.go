package overlay

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
)

// The atlas and the pictures both rely on the packer for two promises: what it places never
// overlaps, margins included (linear filtering reads one pixel around each picture), and it grows
// the square until its largest side, then refuses.

func TestPlacedRectanglesNeverShareTheirMargins(test *testing.T) {
	packer := shelves{smallestSide: 64, largestSide: 256, margin: 1}
	resize := func(side int) {}
	var placed []image.Rectangle
	for index := range 60 {
		bounds, found := packer.place(10+index%7, 6+index%5, resize)
		if !found {
			test.Fatalf("rectangle %d found no room in a %d-pixel square", index, packer.side)
		}
		outer := bounds.Inset(-packer.margin)
		if !outer.In(image.Rect(0, 0, packer.side, packer.side)) {
			test.Fatalf("rectangle %d with its margin, %v, leaves the %d-pixel square", index, outer, packer.side)
		}
		for _, other := range placed {
			if outer.Overlaps(other.Inset(-packer.margin)) {
				test.Fatalf("%v and %v share their margins", bounds, other)
			}
		}
		placed = append(placed, bounds)
	}
}

func TestTheSquareDoublesUntilItsLargestSideThenRefuses(test *testing.T) {
	packer := shelves{smallestSide: 32, largestSide: 128}
	var sides []int
	resize := func(side int) { sides = append(sides, side) }
	for {
		if _, found := packer.place(30, 30, resize); !found {
			break
		}
	}
	want := []int{32, 64, 128}
	if len(sides) != len(want) || sides[0] != want[0] || sides[1] != want[1] || sides[2] != want[2] {
		test.Fatalf("the square was made %v pixels wide; want %v", sides, want)
	}
	if packer.side != 128 {
		test.Fatalf("a refused place changed the side to %d", packer.side)
	}
}

// A packer grows to its own maximum, or to the device's largest side when that is less, and is
// first made at its initial side, or at that largest one when that is less.
func TestThePackersSidesAreTheSmallerOfItsOwnAndTheDevices(test *testing.T) {
	cases := []struct {
		largest            int
		smallest, greatest int
	}{
		{largest: 16384, smallest: 512, greatest: 8192}, // a desktop: the packer's own
		{largest: 2048, smallest: 512, greatest: 2048},  // a phone
		{largest: 256, smallest: 256, greatest: 256},    // a device smaller than the first side
		{largest: 0, smallest: 0, greatest: 0},          // a device that could not say
	}
	for _, each := range cases {
		packer := shelves{}
		packer.limit(512, 8192, each.largest)
		if packer.smallestSide != each.smallest || packer.largestSide != each.greatest {
			test.Errorf("on a device of %d the sides are %d to %d, want %d to %d",
				each.largest, packer.smallestSide, packer.largestSide, each.smallest, each.greatest)
		}
	}
}

// A disc, a ring, a shadow and a glyph given the same numbers are four pictures, each its own
// shape: the key's kind keeps them apart.
func TestShapesAndAGlyphWithTheSameNumbersAreDifferentPictures(test *testing.T) {
	painter := newTestPainter(test)
	atlas := painter.atlas
	const number = 12
	entries := []atlasEntry{atlas.disc(number), atlas.ring(number, 0), atlas.shadow(number, 0),
		atlas.glyph(painter.fonts, textFace, number, rune(0))}
	entries = append(entries, atlas.ring(number, number), atlas.glyph(painter.fonts, textFace, number, 'A'))
	for first := range entries {
		for second := first + 1; second < len(entries); second++ {
			if !entries[first].Bounds.Empty() && entries[first].Bounds == entries[second].Bounds {
				test.Errorf("pictures %d and %d share their place in the atlas, %v", first, second, entries[first].Bounds)
			}
		}
	}
	if len(atlas.entries) < len(entries) {
		test.Errorf("%d pictures asked for, %d kept", len(entries), len(atlas.entries))
	}
}

// copyAlpha gives the bytes image/draw gives, for a source that starts away from its origin, an
// area that runs past either picture's edge and an area that does not reach them: it replaced
// image/draw only to be faster.
func TestCopyingAlphaGivesTheBytesImageDrawGives(test *testing.T) {
	from := image.NewAlpha(image.Rect(3, 5, 23, 17))
	for index := range from.Pix {
		from.Pix[index] = byte(index*37 + 11)
	}
	cases := []struct {
		name    string
		area    image.Rectangle
		fromMin image.Point
	}{
		{"whole", image.Rect(4, 2, 24, 14), image.Pt(3, 5)},
		{"inside", image.Rect(10, 10, 15, 12), image.Pt(8, 9)},
		{"past the source", image.Rect(0, 0, 30, 30), image.Pt(10, 10)},
		{"past the destination", image.Rect(25, 25, 50, 50), image.Pt(3, 5)},
		{"before the source", image.Rect(0, 0, 10, 10), image.Pt(0, 0)},
	}
	for _, sample := range cases {
		want := image.NewAlpha(image.Rect(0, 0, 32, 32))
		got := image.NewAlpha(image.Rect(0, 0, 32, 32))
		for index := range want.Pix {
			want.Pix[index], got.Pix[index] = 200, 200
		}
		draw.Draw(want, sample.area, from, sample.fromMin, draw.Src)
		copyAlpha(got, sample.area, from, sample.fromMin)
		if !bytes.Equal(want.Pix, got.Pix) {
			test.Errorf("copying %s differs from image/draw", sample.name)
		}
	}
}

// A rectangle exactly as large as the square, less its margin on both sides, fits without growing.
func TestARectangleThatFillsTheSquareFitsWithoutGrowing(test *testing.T) {
	packer := shelves{side: 64, smallestSide: 64, largestSide: 128, margin: 1}
	grown := false
	bounds, found := packer.place(62, 62, func(int) { grown = true })
	if !found || grown || bounds.Min.X != 1 || bounds.Min.Y != 1 {
		test.Fatalf("a 62-pixel square in a 64-pixel one: placed %v at %v, grown %v", found, bounds, grown)
	}
	if _, found := packer.place(1, 1, func(int) { grown = true }); !found || !grown {
		test.Fatal("one more pixel after a full square did not grow it")
	}
}

func TestAtlasGrowsAndKeepsItsPictures(test *testing.T) {
	painter := newTestPainter(test)
	first := painter.atlas.glyph(painter.fonts, textFace, 40, 'W')
	before := painter.atlas.Image.Pix[first.Bounds.Min.Y*painter.atlas.Image.Stride:][:painter.atlas.Image.Stride]
	saved := append([]byte{}, before...)
	for size := 41; painter.atlas.Size() == initialAtlasSize; size++ {
		drawCommonCharacters(painter.atlas, painter.fonts, textFace, size)
	}
	again := painter.atlas.glyph(painter.fonts, textFace, 40, 'W')
	if again.Bounds != first.Bounds {
		test.Fatalf("pictures never move")
	}
	row := painter.atlas.Image.Pix[first.Bounds.Min.Y*painter.atlas.Image.Stride:]
	for column := first.Bounds.Min.X; column < first.Bounds.Max.X; column++ {
		if row[column] != saved[column] {
			test.Fatalf("growing the atlas changed a picture")
		}
	}
}

func TestTheAtlasChangesOnlyForCharactersItHasNotDrawn(test *testing.T) {
	painter := newTestPainter(test)
	var list draw2d.List
	list.Text("Harbour", 10, 30, 14, draw2d.Regular, white)
	paintFrame(painter, &list)
	version := painter.Atlas().Version
	paintFrame(painter, &list)
	if painter.Atlas().Version != version {
		test.Fatal("the same text drawn again changed the atlas")
	}
	list.Reset()
	list.Text("Harbour", 10, 30, 37, draw2d.Bold, white) // a size and weight not drawn yet
	paintFrame(painter, &list)
	if painter.Atlas().Version == version {
		test.Fatal("text at a new size left the atlas as it was")
	}
}

// BenchmarkGrowingTheAtlas is the CPU copy when the atlas doubles 512 -> 1024 -> 2048 (the GPU then
// receives the whole 4 MiB image again).
func BenchmarkGrowingTheAtlas(benchmark *testing.B) {
	benchmark.ReportAllocs()
	for range benchmark.N {
		atlas := newAtlas() // 512
		atlas.resize(1024)
		atlas.resize(2048)
	}
}

// glyphsDrawn counts the glyphs the atlas holds of a face at a size.
func glyphsDrawn(atlas *Atlas, name faceName, size int) int {
	count := 0
	for key := range atlas.entries {
		if key.kind == glyphEntry && key.face == name && key.size == size {
			count++
		}
	}
	return count
}

// A text drawn at a new size draws only the characters it writes into the atlas. A pinch or a
// zoom passes through a new size at nearly every frame: drawing the two hundred common characters
// of each, as the overlay once did, cost a frame twelve times its time and doubled the atlas.
func TestANewTextSizeDrawsOnlyTheCharactersItWrites(test *testing.T) {
	painter := newTestPainter(test)
	var list draw2d.List
	list.Text("Quay", 10, 40, 17, draw2d.Regular, draw2d.Color{1, 1, 1, 1})
	painter.Paint(&scene.Overlay{Drawing: &list}, nil, testFrame())
	if drawn := glyphsDrawn(painter.atlas, regularFace, 17); drawn != len("Quay") {
		test.Errorf("a text of four letters drew %d glyphs at its size, want 4", drawn)
	}
}

// storeInAFrame stores a picture as a frame of its own: the atlas may start again for it, once,

// zoomedOverlay is a header and a label, the text a zoom redraws at every scale it passes.
func zoomedOverlay() *scene.Overlay {
	overlay := &scene.Overlay{Header: []scene.HeaderLine{{Text: "Harbour"}, {Text: "Tide 3"}}}
	overlay.AddLabel(&scene.Label{Text: "Quay", Badge: "2", Point: graphics.Vector{0, 0, 0, 1}})
	return overlay
}

// A zoom from 1× to 3× draws the overlay's text at about two hundred sizes, each needed for one
// frame only. The atlas keeps what the frame needs, not every size it passed: it no longer grows
// to its largest side (8192, 64 MB, uploaded again at every growth) for two lines and a label.
func TestAZoomKeepsOnlyTheSizesItShowsInTheAtlas(test *testing.T) {
	painter := newTestPainter(test)
	overlay, frame := zoomedOverlay(), testFrame()
	for step := 0; step <= 200; step++ {
		frame.Scale = 1 + float32(step)/100
		painter.Paint(overlay, nil, frame)
	}
	if side := painter.atlas.Size(); side > 512 {
		test.Errorf("after a zoom from 1x to 3x the atlas is %d pixels a side, want at most 512", side)
	}
}

// A frame painted on an atlas that started again under it looks as it does on a fresh atlas:
// the same quads on screen, each reading the same coverage.
func TestAFrameAfterTheAtlasStartsAgainLooksAsOnAFreshAtlas(test *testing.T) {
	zoomed, overlay, frame := newTestPainter(test), zoomedOverlay(), testFrame()
	for step := 0; step <= 200; step++ {
		frame.Scale = 1 + float32(step)/100
		zoomed.Paint(overlay, nil, frame)
	}
	fresh := newTestPainter(test)
	want := drawnQuads(fresh, fresh.Paint(overlay, nil, frame))
	if got := drawnQuads(zoomed, zoomed.Paint(overlay, nil, frame)); !slices.Equal(got, want) {
		test.Errorf("after the zoom the frame draws %d quads differently from a fresh atlas's %d", len(got), len(want))
	}
}

// drawnQuad is what a quad shows: where on screen, and how much coverage it reads.
type drawnQuad struct {
	screen   [4]float32
	coverage int
}

// drawnQuads reads each quad's place and the coverage under its atlas rectangle.
func drawnQuads(painter *Painter, quads []Quad) []drawnQuad {
	drawn := make([]drawnQuad, len(quads))
	for index, quad := range quads {
		total := 0
		left, top := int(math.Floor(float64(quad.Atlas[0]))), int(math.Floor(float64(quad.Atlas[1])))
		right, bottom := int(math.Ceil(float64(quad.Atlas[2]))), int(math.Ceil(float64(quad.Atlas[3])))
		for y := top; y < bottom; y++ {
			for x := left; x < right; x++ {
				total += int(painter.atlas.Image.AlphaAt(x, y).A)
			}
		}
		drawn[index] = drawnQuad{screen: quad.Screen, coverage: total}
	}
	return drawn
}

// An atlas that started again holds nothing outside its pictures: the empty margin each picture
// keeps (entryPadding), which smooth sampling reads at its edges, shows nothing of what was there
// before. A zoom from 1x to 3x starts the atlas again many times.
func TestAnAtlasThatStartsAgainHoldsNothingOutsideItsPictures(test *testing.T) {
	painter := newTestPainter(test)
	overlay, frame := zoomedOverlay(), testFrame()
	for step := 0; step <= 200; step++ {
		frame.Scale = 1 + float32(step)/100
		painter.Paint(overlay, nil, frame)
	}
	inside := image.NewAlpha(painter.atlas.Image.Bounds())
	for _, entry := range painter.atlas.entries {
		draw.Draw(inside, entry.Bounds, image.NewUniform(color.Alpha{A: 255}), image.Point{}, draw.Src)
	}
	stray := 0
	for index, coverage := range painter.atlas.Image.Pix {
		if coverage != 0 && inside.Pix[index] == 0 {
			stray++
		}
	}
	if stray != 0 {
		test.Errorf("%d pixels outside every picture still hold coverage", stray)
	}
}

// wordyOverlay is a drawing of lines of text with many different letters, so two sizes of it
// fill an atlas that one size fits in.
func wordyOverlay(lines int) *scene.Overlay {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789áéíóúàèìòùâêîôûäëïöüñçÁÉÍÓÚÑÇ"
	drawing := &draw2d.List{}
	for line := range lines {
		drawing.Text(letters, 10, float32(20+line*14), float32(10+line), draw2d.Regular, draw2d.MustHex("#ffffff"))
	}
	return &scene.Overlay{Drawing: drawing}
}

// alternatingUploads paints frames at two scales in turn, after a few to settle, and gives how
// many of the next frames changed the atlas (a new upload of it) and how long they took.
func alternatingUploads(test *testing.T, overlay *scene.Overlay, scales [2]float32, frames int) (int, time.Duration) {
	test.Helper()
	painter := newTestPainter(test)
	frame := testFrame()
	for step := range 8 {
		frame.Scale = scales[step%2]
		painter.Paint(overlay, nil, frame)
	}
	uploads, started := 0, time.Now()
	for step := range frames {
		frame.Scale = scales[step%2]
		before := painter.atlas.Version
		painter.Paint(overlay, nil, frame)
		if painter.atlas.Version != before {
			uploads++
		}
	}
	return uploads, time.Since(started)
}

// Two sizes taken in turn, frame after frame (a pinch that rocks between two zooms, two windows'
// worth of scales), settle in the atlas: once both have been drawn, it holds both, and frames stop
// changing it. When the two together do not fit at its side but each does alone, the atlas starts
// again at every frame instead of growing: every frame draws all its text again and the backend
// uploads the whole atlas again.
func TestTwoSizesInTurnSettleInTheAtlas(test *testing.T) {
	examples := []struct {
		lines  int
		scales [2]float32
	}{{4, [2]float32{1, 1.5}}, {1, [2]float32{3, 4}}, {6, [2]float32{2, 3}}}
	for _, example := range examples {
		uploads, took := alternatingUploads(test, wordyOverlay(example.lines), example.scales, 20)
		if uploads > 0 {
			test.Errorf("%d lines at scales %v in turn: %d of 20 settled frames changed the atlas (%v for the 20)",
				example.lines, example.scales, uploads, took)
		}
	}
}

// as the painter's first pass over a frame lets it.
func storeInAFrame(atlas *Atlas, key entryKey, mask *image.Alpha) {
	atlas.beginFrame()
	atlas.store(key, mask, atlasEntry{})
	atlas.restartable, atlas.restarted = false, false
}

// Two pictures that do not fit together, shown in turn: the first time one comes back, the atlas
// starts again, as a zoom passing through sizes would; the second time running, the atlas grows
// so both settle in it, rather than emptying it at every frame.
func TestTheAtlasGrowsOnlyWhenAPictureComesBackTwiceRunning(test *testing.T) {
	atlas := newAtlas()
	const side = initialAtlasSize * 3 / 5 // two cannot share the atlas, across or down
	mask := image.NewAlpha(image.Rect(0, 0, side, side))
	first, second := entryKey{kind: 1, size: side}, entryKey{kind: 2, size: side}
	storeInAFrame(atlas, first, mask)
	storeInAFrame(atlas, second, mask) // starts again: the first is dropped
	storeInAFrame(atlas, first, mask)  // came back once: starts again
	if atlas.Size() != initialAtlasSize {
		test.Fatalf("a picture coming back once grew the atlas to %d", atlas.Size())
	}
	storeInAFrame(atlas, second, mask) // came back twice running: grows
	if atlas.Size() <= initialAtlasSize {
		test.Errorf("a picture coming back twice running left the atlas at %d", atlas.Size())
	}
}

// hugeGlyphFont is a 636-byte TrueType font (testdata/huge-glyph.ttf, made with fontTools) whose
// glyph for a is a square of 30,000 units in an em of 16: 30,000 pixels a side at 16 pixels, as a
// broken or hostile font may say. Its a moves the pen one em.
func hugeGlyphFont(test testing.TB) []byte {
	test.Helper()
	data, err := os.ReadFile("testdata/huge-glyph.ttf")
	if err != nil {
		test.Fatal(err)
	}
	return data
}

// Rasterised, the huge font's a would take gigabytes (a mask of 900 million pixels, and some
// four times as much while x/image draws it). It is refused from its bounds, before any
// rasterising: not drawn, it keeps its advance, and the atlas keeps why for the painter to report.
func TestAGlyphFarLargerThanItsSizeIsNotRasterised(test *testing.T) {
	const size = 16
	loaded, err := loadFonts(withBuiltInFonts(test, Fonts{Regular: hugeGlyphFont(test), Folders: []string{}}))
	if err != nil {
		test.Fatal(err)
	}
	atlas := newAtlas()
	entry := atlas.glyph(loaded, regularFace, size, 'a')
	if !entry.Bounds.Empty() || entry.Advance != size {
		test.Errorf("the huge a was placed at %v, advancing %v; want nothing drawn, advancing one em", entry.Bounds, entry.Advance)
	}
	if !errors.Is(atlas.refusedGlyph, glyphTooLarge) {
		test.Errorf("the atlas kept %v, not %s", atlas.refusedGlyph, glyphTooLarge.Name())
	}
}

// A character a font lacks, with no system font to stand in (the 3DS has none), reaches
// rasteriseGlyph with the font's own face, and x/image draws it with the font's .notdef, its glyph
// 0, which may be as large as any other, before saying it was not found. testdata/huge-notdef.ttf
// is testdata/huge-glyph.ttf with a's outline given to its .notdef too (made with fontTools): its
// .notdef is 1,875 ems square, and GlyphBounds answers not found for glyph 0, so the size limit
// never sees it. At 1 pixel it costs tens of megabytes, cheap to show; at 16 it is the 900 million
// pixels, gigabytes, the limit exists to refuse. The character still draws nothing and takes no
// room, as a missing one always has: no .notdef box.
func TestACharacterTheFontLacksDoesNotRasteriseAHugeNotdef(test *testing.T) {
	const size, lacking = 1, 'b'
	const largestAllocation = 1 << 20 // bytes: far more than a glyph within the limit takes
	const notdefInEms = 30000 / 16    // its side: 30,000 units in an em of 16
	data, err := os.ReadFile("testdata/huge-notdef.ttf")
	if err != nil {
		test.Fatal(err)
	}
	loaded, err := loadFonts(Fonts{Regular: data, Folders: []string{}})
	if err != nil {
		test.Fatal(err)
	}
	face := loaded.faceFor(regularFace, size, lacking)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	mask, entry, err := rasteriseGlyph(face, size, lacking)
	runtime.ReadMemStats(&after)
	if mask != nil || entry != (atlasEntry{}) || err != nil {
		test.Errorf("%q, which the font lacks, drew %v at %+v (%v); want nothing, taking no room", lacking, mask != nil, entry, err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > largestAllocation {
		test.Errorf("%q, which the font lacks, allocated %d MB, drawing a .notdef %d ems across; the limit is %d",
			lacking, allocated>>20, notdefInEms, largestGlyphInEms)
	}
}

// fuzzedGlyphSize is the size, in pixels, FuzzRasterisingAGlyph draws at: small, so a glyph that
// escaped largestGlyphInEms would cost far more than the limit lets one cost.
const fuzzedGlyphSize = 2

// largestFuzzedGlyphAllocation is the most one glyph may allocate at fuzzedGlyphSize: far more than
// its outline and its mask within the limit take, far less than a glyph that escapes it (the
// .notdef of testdata/huge-notdef.ttf takes about 80 MB at this size).
const largestFuzzedGlyphAllocation = 32 << 20

// FuzzRasterisingAGlyph draws a character of any file read as a font, plainly and emboldened, as
// the atlas does: what a font file says of its glyphs, broken or hostile, must neither panic nor
// cost more than largestGlyphInEms lets a glyph cost. It starts from Go Regular and from the two
// fonts in testdata, whose glyphs (one the .notdef) are thousands of ems across.
func FuzzRasterisingAGlyph(f *testing.F) {
	f.Add(goregular.TTF, 'a')
	for _, name := range []string{"testdata/huge-glyph.ttf", "testdata/huge-notdef.ttf"} {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data, 'a')
		f.Add(data, 'b')
	}
	f.Fuzz(func(test *testing.T, data []byte, character rune) {
		parsed, err := parseFont(fontSource{data: data})
		if err != nil {
			return // a refusal, as loadFonts gives a broken file
		}
		face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: fuzzedGlyphSize, DPI: 72, Hinting: font.HintingVertical})
		if err != nil {
			return
		}
		for _, drawn := range []font.Face{face, newEmboldened(face, fuzzedGlyphSize)} {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			rasteriseGlyph(drawn, fuzzedGlyphSize, character)
			runtime.ReadMemStats(&after)
			if allocated := after.TotalAlloc - before.TotalAlloc; allocated > largestFuzzedGlyphAllocation {
				test.Fatalf("%U allocated %d MB at %d pixels", character, allocated>>20, fuzzedGlyphSize)
			}
		}
	})
}

// BenchmarkRasterisingAGlyph is one glyph rasterised (no atlas copy).
func BenchmarkRasterisingAGlyph(benchmark *testing.B) {
	painter := newTestPainter(benchmark)
	face := painter.fonts.face(regularFace, 26)
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for iteration := range benchmark.N {
		rasteriseGlyph(face, 26, rune('A'+iteration%26))
	}
}
