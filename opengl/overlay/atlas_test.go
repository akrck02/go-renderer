package overlay

import (
	"bytes"
	"image"
	"image/draw"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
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
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	atlas := painter.atlas
	const number = 12
	entries := []Entry{atlas.disc(number), atlas.ring(number, 0), atlas.shadow(number, 0),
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

// BenchmarkMakingAShadowMask is a shadow corner picture drawn (circleMask with math.Hypot), the
// cost of a new shadow radius/blur pair.
func BenchmarkMakingAShadowMask(benchmark *testing.B) {
	benchmark.ReportAllocs()
	for range benchmark.N {
		radius, blur := 16, 24
		inner, outer := float64(radius-blur), float64(radius+blur)
		circleMask(radius+blur, func(distance float64) float64 { return 1 - smoothStep(inner, outer, distance) })
	}
}

// BenchmarkGrowingTheAtlas is the CPU copy when the atlas doubles 512 -> 1024 -> 2048 (the GPU then
// receives the whole 4 MiB image again).
func BenchmarkGrowingTheAtlas(benchmark *testing.B) {
	benchmark.ReportAllocs()
	for range benchmark.N {
		atlas := NewAtlas() // 512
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
