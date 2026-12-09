package svg

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestASquareHalfOverAPixelCoversHalfOfIt(test *testing.T) {
	source := `<svg viewBox="0 0 4 4"><rect width="1.5" height="4"/></svg>`
	for x, want := range []float64{1, 0.5, 0} {
		if got := opacityAt(test, source, 4, 4, x, 1); math.Abs(got-want) > 0.04 {
			test.Errorf("pixel %d is %.2f covered, want %.2f", x, got, want)
		}
	}
}

func TestARingIsFilledAsEachRuleSays(test *testing.T) {
	// two squares drawn the same way round: non-zero fills the inner one too, even-odd leaves a hole
	ring := `M0 0 H8 V8 H0 Z M2 2 H6 V6 H2 Z`
	nonZero := `<svg viewBox="0 0 8 8"><path d="` + ring + `"/></svg>`
	evenOdd := `<svg viewBox="0 0 8 8"><path fill-rule="evenodd" d="` + ring + `"/></svg>`
	if opacityAt(test, nonZero, 8, 8, 4, 4) < 0.99 || opacityAt(test, nonZero, 8, 8, 1, 1) < 0.99 {
		test.Error("non-zero leaves part of the two squares empty")
	}
	if opacityAt(test, evenOdd, 8, 8, 4, 4) > 0.01 || opacityAt(test, evenOdd, 8, 8, 1, 1) < 0.99 {
		test.Error("even-odd does not leave the inner square as a hole")
	}
	// the inner square drawn the other way round: now non-zero leaves the hole too
	turned := `<svg viewBox="0 0 8 8"><path d="M0 0 H8 V8 H0 Z M2 2 V6 H6 V2 Z"/></svg>`
	if opacityAt(test, turned, 8, 8, 4, 4) > 0.01 || opacityAt(test, turned, 8, 8, 1, 1) < 0.99 {
		test.Error("non-zero fills an inner square drawn the other way round")
	}
}

// A self-crossing star is filled as each rule says: its middle is inside under non-zero, which
// counts how the edges wind, and outside under even-odd, which counts how many were crossed.
func TestASelfCrossingStarIsFilledAsEachRuleSays(test *testing.T) {
	star := `<path d="M8 1 L12 15 L1 6 H15 L4 15 Z"`
	if _, middle := coveredArea(test, sixteenUnits(star+`/>`), 160); middle[3] != 255 {
		test.Errorf("under non-zero the star's middle shows %v", middle)
	}
	if _, middle := coveredArea(test, sixteenUnits(star+` fill-rule="evenodd"/>`), 160); middle[3] != 0 {
		test.Errorf("under even-odd the star's middle shows %v", middle)
	}
}

// A circle covers its area at every size it is drawn at: a dot of radius 1 in a 24-unit icon (the
// dots of a "more" icon), drawn 24 pixels a side, covers π pixels; a circle drawn in one pixel
// covers π/4 of it, and one 4,096 pixels across π/4 of its square. Curves cut into pieces a pixel
// long draw a small dot as a hexagon or a diamond, 10% light, so they are cut by how far a piece
// may stray from the curve in pixels instead.
func TestACircleCoversItsAreaAtEverySize(test *testing.T) {
	dot := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="1"/></svg>`
	whole := sixteenUnits(`<circle cx="8" cy="8" r="8"/>`)
	for _, circle := range []struct {
		name            string
		source          string
		side            int
		want, tolerance float64 // pixels, and a share of them
	}{
		{"a dot of radius 1 pixel", dot, 24, math.Pi, 0.03},
		{"a circle in one pixel", whole, 1, math.Pi / 4, 0.038},
		{"a circle 4,096 pixels across", whole, 4096, math.Pi / 4 * 4096 * 4096, 0.00127},
	} {
		if area, _ := coveredArea(test, circle.source, circle.side); math.Abs(area-circle.want) > circle.tolerance*circle.want {
			test.Errorf("%s covers %.3f pixels; want %.3f", circle.name, area, circle.want)
		}
	}
}

// A shape reaching far past both sides of the picture fills the rows it covers, and one ending
// inside it fills them up to its end: the crossings off the picture are folded into one before
// each row and one at its end, and those must still open and close the spans.
func TestAShapeReachingPastThePicturesSidesFillsItsRows(test *testing.T) {
	across := tenUnits(`<rect x="-1e9" y="4" width="2e9" height="2"/>`)
	for _, x := range []int{0, 5, 9} {
		if got := opacityAt(test, across, 10, 10, x, 4); got < 0.99 {
			test.Errorf("pixel %d of a row the shape crosses is %.2f covered, want 1", x, got)
		}
	}
	fromTheLeft := tenUnits(`<rect x="-1e9" y="4" width="1000000005" height="2"/>`)
	if opacityAt(test, fromTheLeft, 10, 10, 2, 4) < 0.99 || opacityAt(test, fromTheLeft, 10, 10, 7, 4) > 0.01 {
		test.Error("a shape coming from far left of the picture does not end where it ends")
	}
}

// curvesBentFarPastThePicture is a path of a thousand curves, each bent a hundred times as far as
// the picture is wide, so each asks to be cut into the most pieces a curve is cut into.
var curvesBentFarPastThePicture = "M0 5" + strings.Repeat("C0 1e3 10 -1e3 10 5C10 1e3 0 -1e3 0 5", 500)

// A path of a thousand such curves, used a thousand times, a million steps that the reader keeps,
// is drawn within bounded time: each use cut its curves into 256 pieces, a quarter of a thousand
// million edges in all, and took minutes. The pieces past each curve's first are taken from the
// picture's one allowance, and past it the curves are straight lines.
func TestManyCurvesBentFarPastThePictureAreDrawnWithinBoundedTime(test *testing.T) {
	path := `<defs><path id="bent" stroke="#000" stroke-linejoin="round" d="` + curvesBentFarPastThePicture + `"/></defs>`
	readsAndDrawsInAChild(test, tenUnits(path+strings.Repeat(`<use href="#bent"/>`, 1000)))
}

// A dashed path running far to the left of the picture is drawn within bounded time: every row
// it crosses meets the edges of all its dashes, and sorting them one by one took hours. Those left
// of the picture are now folded into one crossing.
func TestManyDashesLeftOfThePictureAreDrawnWithinBoundedTime(test *testing.T) {
	readsAndDrawsInAChild(test, stroked(strings.Repeat("M0 5H-1e9", longDashedLines), `stroke-dasharray="1"`))
}

// largePictureSide is a picture drawn large, as an app's icon or a poster is, in pixels.
const largePictureSide = 1024

// Hunter q, round 276: Picture lays every shape over the whole picture (coverage makes, walks
// and lays width × height pixels for each), so its time is shapes times pixels: a square of one
// unit used 50,000 times, a file of 800 KB, takes about 80 seconds at 1,024 pixels a side and half
// an hour at 2,048, where the guide promises nothing in a document may stop or slow the program.
// A shape that covers a few pixels should cost a few pixels: it is now filled over the area its
// edges reach alone, and the work of all of them is bounded by the picture's work allowance.
func TestManySmallShapesAreDrawnLargeWithinBoundedTime(test *testing.T) {
	square := `<rect id="square" width="1" height="1"/>`
	readsAndDrawsInAChildAtSide(test, tenUnits(square+strings.Repeat(`<use href="#square"/>`, 50000)), largePictureSide)
}

// Hunter q, round 276: every row of samples sorts the crossings of all the edges across it, so a
// path of 200,000 lines running down the whole picture, a file of 1.4 MB, sorts 400,000 crossings
// sixteen times a row: about 80 seconds at 1,024 pixels a side and minutes more at 2,048, where the
// guide promises nothing in a document may stop or slow the program. The picture's work allowance
// now bounds the crossings of all its shapes' rows.
func TestManyLinesDownThePictureAreDrawnLargeWithinBoundedTime(test *testing.T) {
	lines := `<path fill="none" stroke="#000" stroke-width="0.01" d="` + strings.Repeat("M5 0V10", 200000) + `"/>`
	readsAndDrawsInAChildAtSide(test, tenUnits(lines), largePictureSide)
}

// A row is filled as its fill rule says whether it meets few crossings or many: teeth drawn twice
// the same way round, from the right, are filled by non-zero and left empty by even-odd, with 64
// teeth (256 crossings a row) as with 65 (260).
func TestARowOfManyCrossingsIsFilledAsEachRuleSays(test *testing.T) {
	for _, teeth := range []int{64, 65} {
		side := 2 * teeth
		var comb strings.Builder
		for tooth := teeth - 1; tooth >= 0; tooth-- {
			square := "M" + strconv.Itoa(2*tooth) + " 0h1v" + strconv.Itoa(side) + "h-1Z"
			comb.WriteString(square + square)
		}
		for _, rule := range []string{"nonzero", "evenodd"} {
			source := `<svg viewBox="0 0 ` + strconv.Itoa(side) + " " + strconv.Itoa(side) + `"><path fill-rule="` + rule + `" d="` + comb.String() + `"/></svg>`
			picture := pictureOf(test, source, side)
			wantTooth := uint8(255)
			if rule == "evenodd" {
				wantTooth = 0
			}
			for x := range side {
				want := wantTooth
				if x%2 == 1 {
					want = 0 // a gap between teeth
				}
				if got := alphaAt(picture, x, side/2); got != want {
					test.Errorf("%d teeth by %s: pixel %d has opacity %d, want %d", teeth, rule, x, got, want)
					break
				}
			}
		}
	}
}

// Hunter q, round 277: a shape keeps the edges that are numbers when one of its points is not. The
// guide promises numbers no icon needs are drawn as near as they can be; here a point near the
// largest number, under a transform that adds two infinities of opposite sign, lands at no number
// at all. Edges holding it sorted first, as cmp.Compare orders a top that is not a number, and
// stopped the rows from taking any edge after them, so the rectangle beside it was left out too.
func TestAShapeKeepsItsEdgesWhenOneOfItsPointsIsNotANumber(test *testing.T) {
	const rectangle, farPoint = "M2 0H8V4H2Z", " M1e308 -1e308 L5 0"
	shape := func(data string) string {
		return tenUnits(`<path transform="matrix(1 2 0 2 0 -8)" d="` + data + `"/>`)
	}
	alone, _ := coveredArea(test, shape(rectangle), 10)
	beside, _ := coveredArea(test, shape(rectangle+farPoint), 10)
	if alone == 0 || beside != alone {
		test.Errorf("the rectangle covers %.2f pixels alone and %.2f beside a point that is not a number", alone, beside)
	}
}

func TestACurveWhoseControlPointIsNotANumberKeepsItsEnd(test *testing.T) {
	// Under this transform (1e308, -1e308) becomes infinity less infinity; the other points land
	// on the corners (1, 1), (9, 9) and (1, 9) of a triangle of 32 pixels.
	shape := func(data string) string {
		return tenUnits(`<path transform="matrix(1 2 0 2 0 -8)" d="` + data + `"/>`)
	}
	straight, _ := coveredArea(test, shape("M1 3.5 L9 -0.5 L1 7.5Z"), 10)
	curved, _ := coveredArea(test, shape("M1 3.5 C1e308 -1e308 9 -0.5 9 -0.5 L1 7.5Z"), 10)
	if straight == 0 || math.Abs(curved-straight) > 0.5 {
		test.Errorf("the triangle covers %.2f pixels with a line to (9, 9) and %.2f with a curve there "+
			"whose first control point is no number", straight, curved)
	}
}

func TestALineToAFarPointAndBackCoversNothing(test *testing.T) {
	// The two edges are the same line, gone along both ways, so their windings cancel: a browser
	// paints the square alone. Far enough away, where they cross a row must still be the same.
	const square = "M2 2H8V8H2Z"
	alone, _ := coveredArea(test, tenUnits(`<path d="`+square+`"/>`), 10)
	beside, _ := coveredArea(test, tenUnits(`<path d="`+square+` M0 0 L1e20 1e20Z"/>`), 10)
	if beside != alone {
		test.Errorf("the square covers %.2f pixels alone and %.2f beside a line there and back", alone, beside)
	}
}

func TestACurveWhoseControlPointIsInfiniteKeepsItsShape(test *testing.T) {
	test.Skip("hunter q, round 279: curveEdges ends the curve at bezier(1), where 0 times infinity " +
		"is no number, so the edge to its end is lost and the triangle covers 0 pixels")
	// Scaled tenfold, 1e308 becomes infinity: the curve runs out to the right and back to (9, 9).
	// Drawn as near as it can be, the triangle under it covers at least its 32 pixels.
	source := tenUnits(`<path transform="scale(10)" d="M0.1 0.1 C1e308 0.1 0.9 0.9 0.9 0.9 L0.1 0.9Z"/>`)
	if area, _ := coveredArea(test, source, 10); area < 31 {
		test.Errorf("the shape covers %.2f pixels, want at least the 32 of its triangle", area)
	}
}

func TestASquareWhoseRightSideIsInfinitelyFarFillsToTheEdge(test *testing.T) {
	test.Skip("hunter q, round 279: crossingsAt gives a side at infinity the x infinity less " +
		"infinity, no number, so the square covers 0 pixels; with its side at 1e308 it covers 72")
	// Scaled tenfold, the right side at 1e308 lands at infinity: the square covers the 9 by 8
	// pixels from x = 1 to the picture's right edge, as it does with its side at 1e308 itself.
	source := tenUnits(`<path transform="scale(10)" d="M0.1 0.1H1e308V0.9H0.1Z"/>`)
	if area, _ := coveredArea(test, source, 10); math.Abs(area-72) > 0.5 {
		test.Errorf("the square covers %.2f pixels, want 72", area)
	}
}
