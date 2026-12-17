package svg

import (
	"runtime"
	"slices"
	"strings"
	"testing"
)

// A dashed stroke paints its dashes and leaves its gaps, from where its offset says.
func TestADashedStrokePaintsItsDashesAndLeavesItsGaps(test *testing.T) {
	dashed := stroked("M0 5 H10", `stroke-dasharray="2 2"`) // dashes from 0 to 2, 4 to 6, 8 to 10
	for x, want := range map[int]float64{1: 1, 2: 0, 3: 0, 5: 1, 9: 1} {
		if got := opacityAt(test, dashed, 10, 10, x, 5); got < want-0.01 || got > want+0.01 {
			test.Errorf("pixel %d of the dashed line covers %.2f, want %.0f", x, got, want)
		}
	}
	shifted := stroked("M0 5 H10", `stroke-dasharray="2 2" stroke-dashoffset="2"`) // a gap first
	if got := opacityAt(test, shifted, 10, 10, 1, 5); got > 0.01 {
		test.Errorf("with an offset of a dash, the line starts painted: %.2f", got)
	}
}

// longDashedLines is how many lines the dashed path of the test below draws, each a thousand
// million units long, far past the picture.
const longDashedLines = 2_000

// Hunter q, round 275: maximumDashes cut each run of a path into 4,096 dashes at the most, but
// counted them run by run, so a path of many short moves, each to a line far past the picture,
// was cut into 4,096 dashes a line, and stroked with a polygon for each. A document of 20 KB,
// 2,000 such lines in one path, asked for 8 million dashes in one outline: gigabytes, and minutes
// to fill. Every cut is now paid from the picture's one budget of edges, mostEdges.
func TestManyLongDashedLinesAreDrawnWithinBoundedMemory(test *testing.T) {
	readsAndDrawsInAChild(test, stroked(strings.Repeat("M0 5H1e9", longDashedLines), `stroke-dasharray="1"`))
}

// Hunter q, round 276: one dashed line far longer than the picture, a document of 84 bytes, is
// drawn as an icon within the memory FuzzReadingAndDrawingAnSVG allows a document. maximumDashes
// cut a run into 4,096 dashes and the line took 10 MiB; the picture's allowance, then mostAddedPoints,
// gives one line 262,144 cuts, each kept as a run and stroked with a polygon of its own, about
// 1.5 KB a cut, so it takes 402 MiB and seconds. The fuzzer found it in under a minute. A cut now
// takes the corners of its polygon from the budget, pieceCorners, and the budget is half.
func TestALongDashedLineIsDrawnWithinTheFuzzersShareOfMemory(test *testing.T) {
	source := `<svg viewBox="0 0 1 1"><path d="M0 0H1e9" stroke="#000" stroke-dasharray="1"/></svg>`
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	mustRead(test, source).Picture(fuzzPictureSide, fuzzPictureSide)
	runtime.ReadMemStats(&after)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > fuzzersShare(len(source)) {
		test.Errorf("a document of %d bytes made %d MiB", len(source), allocated>>20)
	}
}

// A dash pattern that is not even, a dash of 2 and a gap of 6, starts with its first dash, and an
// offset moves it along the line: forwards by a positive one, backwards by a negative one, which
// counts back from the pattern's end.
func TestAnOffsetMovesAnUnevenDashPatternAlongTheLine(test *testing.T) {
	cases := []struct {
		offset string
		on     []int // the pixels the dashes cover, along a line 20 long
	}{
		{"0", []int{0, 1, 8, 9, 16, 17}},
		{"1", []int{0, 7, 8, 15, 16}},
		{"-1", []int{1, 2, 9, 10, 17, 18}},
		{"-9", []int{1, 2, 9, 10, 17, 18}}, // a whole pattern and one more back
		{"3", []int{5, 6, 13, 14}},
	}
	for _, each := range cases {
		source := `<svg viewBox="0 0 20 20"><path d="M0 10 H20" fill="none" stroke="#000" stroke-width="2" ` +
			`stroke-dasharray="2 6" stroke-dashoffset="` + each.offset + `"/></svg>`
		picture := pictureOf(test, source, 20)
		for x := range 20 {
			want := uint8(0)
			if slices.Contains(each.on, x) {
				want = 255
			}
			if got := alphaAt(picture, x, 10); got != want {
				test.Errorf("offset %s: pixel %d of the line is %d opaque, want %d", each.offset, x, got, want)
			}
		}
	}
}

// A closed outline's dashes go on along its closing side, back to where it started: a dash that
// reaches the last corner follows the close up the left side, not across to anywhere else.
func TestAClosedOutlinesDashesGoOnAlongItsClosingSide(test *testing.T) {
	// the square's sides are 16 long: the dash of 100 starts on the bottom, at 48, past the gap
	source := `<svg viewBox="0 0 20 20"><path d="M2 2 H18 V18 H2 Z" fill="none" stroke="#000" stroke-width="2" stroke-dasharray="1 47 100"/></svg>`
	for _, y := range []int{5, 10, 15} {
		if got := opacityAt(test, source, 20, 20, 2, y); got < 0.99 {
			test.Errorf("the closing side at row %d is %.2f covered, want 1", y, got)
		}
	}
	if got := opacityAt(test, source, 20, 20, 10, 10); got > 0.01 {
		test.Errorf("the middle of the square is %.2f covered: a dash cut across it", got)
	}
}

// Dashes of no length drawn with round caps are dots, as SVG draws them: a pattern "0 5" puts a
// dot every 5 units and paints nothing between; with butt caps they are not seen at all.
func TestDashesOfNoLengthWithRoundCapsAreDots(test *testing.T) {
	dotted := stroked("M0 5 H10", `stroke-dasharray="0 5" stroke-linecap="round"`)
	if got := opacityAt(test, dotted, 10, 10, 5, 5); got < 0.5 {
		test.Errorf("the dot at 5 is %.2f covered, want most of it", got)
	}
	if got := opacityAt(test, dotted, 10, 10, 2, 5); got > 0.01 {
		test.Errorf("between the dots, %.2f is covered", got)
	}
	if area, _ := coveredArea(test, stroked("M0 5 H10", `stroke-dasharray="0 5"`), 10); area > 0.01 {
		test.Errorf("dashes of no length with butt caps cover %.2f pixels, want none", area)
	}
}

// A line drawn in several pieces along one direction is dashed as the same line drawn whole: what
// is left of a dash or a gap at the end of a piece goes on into the next.
func TestALineInPiecesIsDashedAsTheLineWhole(test *testing.T) {
	line := func(data string) []byte {
		source := `<svg viewBox="0 0 20 20"><path d="` + data + `" fill="none" stroke="#000" stroke-width="2" stroke-dasharray="3 2"/></svg>`
		return pictureOf(test, source, 20).Pixels.Pix
	}
	whole := line("M0 10 H20")
	for _, pieces := range []string{"M0 10 H4 H20", "M0 10 H7 H11 H20", "M0 10 H1 H2 H3 H4 H5 H6 H7 H8 H9 H20"} {
		if !slices.Equal(line(pieces), whole) {
			test.Errorf("the line %q is not dashed as the line drawn whole", pieces)
		}
	}
}
