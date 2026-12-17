package svg

import (
	"math"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// stroked is a document of 10 units a side with one stroked path, drawn at a pixel a unit.
func stroked(data, attributes string) string {
	return `<svg viewBox="0 0 10 10"><path fill="none" stroke="#000" stroke-width="2" ` + attributes + ` d="` + data + `"/></svg>`
}

func TestALinesCapsReachAsFarAsTheirKindSays(test *testing.T) {
	line := "M2 5 H8" // two units wide: rows 4 and 5, from x 2 to 8
	cases := []struct {
		cap                  string
		beforeEnd, roundPart float64 // pixel (1,5), past the start; pixel (1,4), the cap's corner
	}{
		{"butt", 0, 0},
		{"square", 1, 1},
		{"round", 0.785, 0.785}, // a quarter of a circle of radius 1: π/4 of the pixel
	}
	for _, each := range cases {
		source := stroked(line, `stroke-linecap="`+each.cap+`"`)
		if got := opacityAt(test, source, 10, 10, 1, 5); got < each.beforeEnd-0.05 || got > each.beforeEnd+0.05 {
			test.Errorf("a %s cap covers %.2f of the pixel past the line's end, want %.2f", each.cap, got, each.beforeEnd)
		}
		if got := opacityAt(test, source, 10, 10, 1, 4); got < each.roundPart-0.05 || got > each.roundPart+0.05 {
			test.Errorf("a %s cap covers %.2f of the pixel at its corner, want %.2f", each.cap, got, each.roundPart)
		}
		if got := opacityAt(test, source, 10, 10, 4, 5); got < 0.99 {
			test.Errorf("with a %s cap the line itself covers only %.2f", each.cap, got)
		}
	}
}

func TestALineOfNoLengthWithSquareCapsMarksItsPoint(test *testing.T) {
	picture := pictureOf(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"><line x1="10" y1="10" x2="10" y2="10" stroke="black" stroke-width="6" stroke-linecap="square"/></svg>`, 20)
	if alphaAt(picture, 12, 12) != 255 || alphaAt(picture, 14, 10) != 0 {
		test.Fatal("a square cap on a point is not the 6 × 6 square around it")
	}
}

func TestACornerIsJoinedAsItsKindSays(test *testing.T) {
	corner := "M2 2 H8 V8" // its outer corner is the pixel from (8,0) to (9,1)
	for join, want := range map[string]float64{"miter": 1, "bevel": 0.5, "round": 0.785} {
		source := stroked(corner, `stroke-linejoin="`+join+`"`)
		if got := opacityAt(test, source, 10, 10, 8, 1); got < want-0.05 || got > want+0.05 {
			test.Errorf("a %s join covers %.2f of the outer corner's pixel, want %.2f", join, got, want)
		}
	}
	// past the miter limit a miter is cut to a bevel: a sharp turn, limit 1
	sharp := stroked("M1 1 L9 5 L1 9", `stroke-miterlimit="1"`)
	if got := opacityAt(test, sharp, 10, 10, 9, 5); got > 0.5 {
		test.Errorf("a miter past its limit still reaches its point: %.2f", got)
	}
}

// A sharp corner is drawn with its miter's point only under a miter limit that allows it: at
// SVG's default of 4 a corner this sharp is cut (bevelled), and at 100 its spike is drawn.
func TestASharpCornersSpikeFollowsTheMiterLimit(test *testing.T) {
	corner := `<path d="M7.5 2 L8 10 L8.5 2" stroke="#000" stroke-width="0.5" fill="none"`
	cut, _ := coveredArea(test, sixteenUnits(corner+`/>`), 160)
	spiked, _ := coveredArea(test, sixteenUnits(corner+` stroke-miterlimit="100"/>`), 160)
	if !(spiked > cut+50) {
		test.Errorf("the corner covers %.1f pixels with a miter limit of 100 and %.1f with 4; want the spike to add", spiked, cut)
	}
}

// A closed outline's stroke has no ends: its last corner is joined like the others.
func TestAClosedOutlinesStrokeHasNoEnds(test *testing.T) {
	square := stroked("M2 2 H8 V8 H2 Z", ``)
	if got := opacityAt(test, square, 10, 10, 1, 1); got < 0.99 {
		test.Errorf("the closing corner covers %.2f, not joined as the others", got)
	}
	if got := opacityAt(test, square, 10, 10, 5, 5); got > 0.01 {
		test.Errorf("the inside of a stroked square is painted: %.2f", got)
	}
}

// An open outline that ends where it began has two ends, not a corner: each gets its cap (butt,
// by default), and nothing is joined across them, unlike the same outline closed.
func TestAnOpenOutlineEndingWhereItBeganIsCappedNotJoined(test *testing.T) {
	open := stroked("M2 2 H8 V8 H2 V2", ``)
	if got := opacityAt(test, open, 10, 10, 1, 1); got > 0.01 {
		test.Errorf("the open outline's start and end are joined: %.2f of the corner past them", got)
	}
	if got := opacityAt(test, open, 10, 10, 8, 1); got < 0.99 {
		test.Errorf("the open outline's own corner is not joined: %.2f", got)
	}
}

// A closed path whose last point is its first is stroked as the same path without that point:
// the close adds an edge of no length, which must not make a corner of its own.
func TestAClosedPathEndingWhereItBeganIsStrokedAsOneWithout(test *testing.T) {
	plain, _ := coveredArea(test, sixteenUnits(`<path d="M4 4 H12 V12 H4 Z" stroke="#000" stroke-width="2" fill="none"/>`), 160)
	repeated, _ := coveredArea(test, sixteenUnits(`<path d="M4 4 H12 V12 H4 V4 Z" stroke="#000" stroke-width="2" fill="none"/>`), 160)
	if math.Abs(plain-repeated) > 1 {
		test.Errorf("with its first point repeated the square's stroke covers %.1f pixels; without, %.1f", repeated, plain)
	}
}

// A closed run of two points goes there and back: joined at both ends, never capped.
func TestAClosedRunOfTwoPointsIsJoinedNotCapped(test *testing.T) {
	square := stroked("M2 5 H8 Z", `stroke-linecap="square"`)
	if got := opacityAt(test, square, 10, 10, 1, 5); got > 0.01 {
		test.Errorf("a closed line gets square caps: %.2f past its end", got)
	}
	round := stroked("M2 5 H8 Z", `stroke-linejoin="round"`)
	if got := opacityAt(test, round, 10, 10, 1, 5); got < 0.2 {
		test.Errorf("a closed line's round joins are missing: %.2f past its end", got)
	}
}

// Only what a path draws is stroked: a move alone paints nothing, even with caps that would give
// it a dot, and a closed run's start gets no dot of its own.
func TestAMoveAloneIsNotStroked(test *testing.T) {
	lone := stroked("M1 1 M5 5 H8", `stroke-linecap="round"`)
	if got := opacityAt(test, lone, 10, 10, 1, 1); got > 0.01 {
		test.Errorf("a move with nothing drawn from it paints a dot: %.2f", got)
	}
	triangle := `<svg viewBox="0 0 40 40"><path fill="none" stroke="#000" stroke-width="8" stroke-linecap="square" ` +
		`stroke-linejoin="bevel" d="M10 10 L30 10 L20 30 Z"/></svg>`
	if got := opacityAt(test, triangle, 40, 40, 7, 7); got > 0.01 {
		test.Errorf("a closed triangle's start gets a square cap: %.2f", got)
	}
}

func TestAnOutlineWithoutFillLeavesItsMiddleEmpty(test *testing.T) {
	// the Lucide way: fill none, a stroke of 2 in a 24 view box
	picture := pictureOf(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="2"><rect x="4" y="4" width="16" height="16"/></svg>`, 48)
	if alphaAt(picture, 24, 24) != 0 {
		test.Fatal("the middle of an outline is painted")
	}
	if alphaAt(picture, 8, 24) != 255 { // the stroke at x = 4 in the view box spans 3–5, pixels 6–10
		test.Fatalf("the stroke, scaled with the view box, leaves alpha %d where it lies", alphaAt(picture, 8, 24))
	}
}

// A stroke is drawn where the transform takes it, its width and caps with it: a line stretched
// four times across by scale(4, 1) is four times as wide, round caps and all, and a skew, which
// keeps areas, keeps the stroke's. So the outline is stroked in the shape's own units and then
// placed, rather than stroked with a width scaled by one number, which leaves the stretched line
// half as wide and the skewed one wider.
func TestAStrokeIsStretchedAndSkewedWithItsShape(test *testing.T) {
	const pixelsPerUnit = 10
	for _, line := range []struct {
		name, body      string
		want, tolerance float64 // square units, and a share of them
	}{
		{"stretched", `<path d="M2 0 V16" stroke="#000" stroke-width="1" fill="none" transform="scale(4,1)"/>`, 64, 0.05},
		{"skewed", `<path d="M4 0 V16" stroke="#000" stroke-width="2" fill="none" transform="skewX(30)"/>`, 32, 0.05},
		{"stretched with round caps", `<path d="M2 2 V14" stroke="#000" stroke-width="1" stroke-linecap="round" fill="none" ` +
			`transform="scale(4,1)"/>`, 4 * (12 + math.Pi/4), 0.01},
	} {
		area, _ := coveredArea(test, sixteenUnits(line.body), 16*pixelsPerUnit)
		if got := area / (pixelsPerUnit * pixelsPerUnit); math.Abs(got-line.want) > line.tolerance*line.want {
			test.Errorf("the %s line covers %.2f square units; want %.2f", line.name, got, line.want)
		}
	}
}

// A round or square cap past the picture's budget is drawn as a butt, which leaves a dot of no
// length unpainted, and one within it as the polygon it is: the budget bounds how many polygons
// a document of many dots, or of many dashes, can ask for.
func TestACapPastThePicturesBudgetIsDrawnAsAButt(test *testing.T) {
	steps, err := readPathData("M5 5h0")
	if err != nil {
		test.Fatal(err)
	}
	for _, each := range []struct {
		cap              lineCap
		worth, wantEdges int // a polygon's edges: one for each side
	}{{roundCap, roundSides, roundSides}, {squareCap, pieceCorners, 4}} {
		needed := each.worth // the cap's edges: the line of no length is read, so free
		for left, want := range map[int]int{needed - 1: 0, needed: each.wantEdges} {
			drawn := pen{half: 1, cap: each.cap, pixelsPerUnit: 1, left: &budget{edges: left}, placement: identity}
			if got := len(strokeEdges(steps, drawn, nil)); got != want {
				test.Errorf("cap %v with %d edges left: the dot's outline holds %d edges, want %d", each.cap, left, got, want)
			}
		}
	}
}

// Hunter q, round 277: the longest stroked outline the reader keeps, a million steps
// (largestStepCount) in a zigzag of 4 MB, is drawn as an icon within the memory
// FuzzReadingAndDrawingAnSVG allows a document of its size, about 320 MiB. Each step is stroked by
// a polygon of up to pieceCorners corners: once kept as steps and grown piece by piece, about
// 2.5 KB a step, it allocated 2.5 GB, where the guide says sizes that would take gigabytes are
// refused or drawn more plainly. Now its edges, 224 bytes a step at the most, get their room once.
func TestTheLongestStrokedOutlineIsDrawnWithinTheFuzzersShareOfMemory(test *testing.T) {
	source := stroked("M0 0"+strings.Repeat("L9 5L1 9", largestStepCount/2-1), `stroke-width="0.01"`)
	drawing := mustRead(test, source)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	drawing.Picture(fuzzPictureSide, fuzzPictureSide)
	runtime.ReadMemStats(&after)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > fuzzersShare(len(source)) {
		test.Errorf("a document of %d KB made %d MiB", len(source)>>10, allocated>>20)
	}
}

// A document of many long strokes, 63 zigzags of 16,000 lines, 4 MB, asks for a million stroked
// pieces. Each shape bounded on its own and its pieces kept as steps, they allocated 2.2 GB,
// garbage the collector chases on a small device; now they are cut into edges in one list used
// again from shape to shape.
func TestManyLongStrokedShapesAreDrawnWithinTheFuzzersShareOfMemory(test *testing.T) {
	const shapes, linesPerShape = 63, 16000
	zigzag := `<path d="M0 0` + strings.Repeat("L9 5L1 9", linesPerShape/2) + `"/>`
	source := `<svg viewBox="0 0 10 10"><g fill="none" stroke="#000" stroke-width="0.01">` +
		strings.Repeat(zigzag, shapes) + `</g></svg>`
	drawing := mustRead(test, source)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	drawing.Picture(fuzzPictureSide, fuzzPictureSide)
	runtime.ReadMemStats(&after)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > fuzzersShare(len(source)) {
		test.Errorf("a document of %d KB made %d MiB", len(source)>>10, allocated>>20)
	}
}

func TestADetailedDrawingOfTwentyThousandStrokedLinesIsDrawnWhole(test *testing.T) {
	// A map's coastlines, streets and borders: two hundred lines of a hundred pieces each, about
	// 190 KB. Drawings like it, a few hundred KB, are drawn whole in a few tens of MiB, so its last
	// line, a border along the bottom, must still be painted.
	var lines strings.Builder
	for line := range 200 {
		lines.WriteString(`<path d="M0 ` + strconv.Itoa(line%40) + strings.Repeat(" l0.5 0.2 l0.5 -0.2", 50) + `"/>`)
	}
	source := `<svg viewBox="0 0 50 50"><g fill="none" stroke="#000" stroke-width="0.5">` + lines.String() +
		`<path d="M0 48 H50" stroke-width="2"/></g></svg>`
	picture := pictureOf(test, source, 50).Pixels
	if border := picture.NRGBAAt(25, 48); border.A != 255 {
		test.Errorf("the last line of %d KB of stroked lines has an opacity of %d, want 255", len(source)>>10, border.A)
	}
}

func TestADetailedDrawingOfFortyThousandStrokedLinesIsDrawnWhole(test *testing.T) {
	// The same map as above, twice as detailed: four hundred lines of a hundred pieces each, about
	// 380 KB, still a few hundred KB. Each line's edges take the place of the one before, so no
	// shape holds more than a hundred pieces at once, and the last line, the border, is painted.
	var lines strings.Builder
	for line := range 400 {
		lines.WriteString(`<path d="M0 ` + strconv.Itoa(line%40) + strings.Repeat(" l0.5 0.2 l0.5 -0.2", 50) + `"/>`)
	}
	source := `<svg viewBox="0 0 50 50"><g fill="none" stroke="#000" stroke-width="0.5">` + lines.String() +
		`<path d="M0 48 H50" stroke-width="2"/></g></svg>`
	picture := pictureOf(test, source, 50).Pixels
	if border := picture.NRGBAAt(25, 48); border.A != 255 {
		test.Errorf("the last line of %d KB of stroked lines has an opacity of %d, want 255", len(source)>>10, border.A)
	}
}

func TestALongWavyOutlineIsStrokedToItsEnd(test *testing.T) {
	// One outline of 390 waves, a signature or a coastline, then a line across the picture. At 512 pixels each wave is cut into about 48 pieces, 18,000 in all: within the
	// picture's budget, so the whole outline is drawn, its curves at worst as straight lines.
	wave := strings.Repeat("c1 -2 2 2 3 0", 30) + "l-90 3"
	source := `<svg viewBox="0 0 100 100"><path fill="none" stroke="#000" stroke-width="2" d="M5 5` +
		strings.Repeat(wave, 13) + `L95 95"/></svg>`
	picture := pictureOf(test, source, 512).Pixels
	if middle := picture.NRGBAAt(256, 355); middle.A != 255 {
		test.Errorf("the middle of the outline's last line has an opacity of %d, want 255", middle.A)
	}
}
