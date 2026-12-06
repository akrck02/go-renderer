package overlay

import "testing"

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

// A zoom writes in one size after another; the cache keeps only the last few, reusing their room.
func TestWritingInManySizesKeepsOnlyAFewOfThem(test *testing.T) {
	var cache lineGlyphCache
	first := cache.glyphsFor(textFace, 10)
	for size := 11; size < 11+3*keptLineFaces; size++ {
		cache.glyphsFor(textFace, size)
	}
	if allocations := testing.AllocsPerRun(10, func() { cache.glyphsFor(textFace, 100) }); allocations != 0 {
		test.Fatalf("taking a slot for a new size allocated %v times", allocations)
	}
	for _, glyphs := range cache.slots {
		if glyphs == first && glyphs.face.size == 10 {
			test.Fatal("the first size is still kept after many others")
		}
	}
}
