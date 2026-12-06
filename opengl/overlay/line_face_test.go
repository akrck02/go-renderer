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

// A Measurer never draws, so the faces it measures in keep no atlas entries: a long zoom measures
// in hundreds of sizes, and each would otherwise carry its glyphs' entries for nothing.
func TestAMeasurerKeepsNoAtlasEntries(test *testing.T) {
	measurer, err := NewMeasurer(Fonts{Folders: []string{}})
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
