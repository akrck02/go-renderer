package svg

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// closeColour tells whether two colours are the same to within a step of 8 bits.
func closeColour(one, other draw2d.Color) bool {
	for channel := range one {
		if difference := one[channel] - other[channel]; difference > 1.0/255 || difference < -1.0/255 {
			return false
		}
	}
	return true
}

func TestAGroupPassesItsColoursAndPlaceDown(test *testing.T) {
	drawing := mustRead(test, document(
		`<g fill="none" stroke="#f00" stroke-width="2" stroke-linecap="round" transform="translate(10 0)">`+
			`<path d="M0 0 L1 0"/><path style="stroke: #00ff00; stroke-linejoin: bevel" d="M0 0 L1 0"/></g>`))
	first, second := drawing.shapes[0], drawing.shapes[1]
	if first.fill.visible() || first.stroke.colour != draw2d.MustHex("#ff0000") || first.strokeWidth != 2 || first.cap != roundCap {
		test.Errorf("the first path does not take its group's paint: %+v", first.look)
	}
	if second.stroke.colour != draw2d.MustHex("#00ff00") || second.join != bevelJoin {
		test.Errorf("a path's own style does not win over its group's: %+v", second.look)
	}
	if start := placedEnd(first, 0); !near(start, point{10, 0}) {
		test.Errorf("the group's move does not place the path: it starts at %v", start)
	}
}

// What a group sets is kept by what it holds unless they say otherwise, as CSS inherits it:
// a shape shown inside a hidden group shows, and "inherit" keeps the group's value.
func TestAShapeSaysOtherwiseThanItsGroupOrInheritsIt(test *testing.T) {
	shown := tenUnits(`<g visibility="hidden"><rect width="10" height="10" visibility="visible"/></g>`)
	if got := opacityAt(test, shown, 10, 10, 5, 5); got < 0.99 {
		test.Errorf("a visible shape in a hidden group is not painted: %.2f", got)
	}
	inherited := `<svg viewBox="0 0 10 10"><g stroke-linecap="round"><path fill="none" stroke="#000" stroke-width="2" ` +
		`stroke-linecap="inherit" d="M2 5 H8"/></g></svg>`
	if got := opacityAt(test, inherited, 10, 10, 1, 4); got < 0.5 {
		test.Errorf("inherit drops the group's round caps: %.2f at the cap's corner", got)
	}
}

// A use of a shape defined elsewhere paints that shape, placed by the use: icon sets draw the
// same piece several times this way.
func TestAUseOfAShapePaintsItWhereTheUseSays(test *testing.T) {
	drawing := mustRead(test, document(
		`<defs><path id="piece" fill="#00ff00" d="M0 0 L1 0"/></defs>`+
			`<use href="#piece" transform="translate(5 0)"/><use xlink:href="#piece" x="0" y="3"/><use href="#nothing"/>`))
	if len(drawing.shapes) != 2 {
		test.Fatalf("two uses give %d shapes, want 2", len(drawing.shapes))
	}
	if start := placedEnd(drawing.shapes[0], 0); !near(start, point{5, 0}) {
		test.Errorf("the first use starts at %v, want (5,0)", start)
	}
	if start := placedEnd(drawing.shapes[1], 0); !near(start, point{0, 3}) {
		test.Errorf("the second use starts at %v, want (0,3)", start)
	}
	if drawing.shapes[0].fill.colour != draw2d.MustHex("#00ff00") {
		test.Errorf("a use does not keep its shape's own colour: %v", drawing.shapes[0].fill.colour)
	}
}

// What is not shown draws nothing, as SVG says: a shape with display none or in a group with
// visibility hidden, and a use that is not shown itself (icons hide a variant this way and show
// another). A use draws a copy of its shape, which keeps the shape's own display: a shape with
// display none is drawn by no use of it, as a browser draws none.
func TestWhatIsNotShownDrawsNothing(test *testing.T) {
	square := `<rect id="square" width="10" height="10"/>`
	for name, body := range map[string]string{
		"display none":                       `<rect width="10" height="10" display="none"/>`,
		"in a hidden group":                  `<g visibility="hidden"><rect width="10" height="10"/></g>`,
		"a use with display none":            `<defs>` + square + `</defs><use href="#square" display="none"/>`,
		"a use with display none by style":   `<defs>` + square + `</defs><use href="#square" style="display:none"/>`,
		"a use with visibility hidden":       `<defs>` + square + `</defs><use href="#square" visibility="hidden"/>`,
		"a use in a hidden group":            `<defs>` + square + `</defs><g visibility="hidden"><use href="#square"/></g>`,
		"a use of a shape with display none": `<rect id="square" width="10" height="10" display="none"/><use href="#square"/>`,
		"a use of a shape hidden by style":   `<rect id="square" width="10" height="10" style="display:none"/><use href="#square"/>`,
	} {
		if covered := opacityAt(test, tenUnits(body), 10, 10, 5, 5); covered > 0 {
			test.Errorf("%s: the middle is %.2f covered, want nothing drawn", name, covered)
		}
	}
}

// A use inside what is never shown (defs, a group with display none, a symbol, a mask) paints
// nothing there, as a browser's does: an icon keeps its variants in defs and shows the one it uses.
func TestAUseInsideWhatIsNotShownPaintsNothing(test *testing.T) {
	square := `<rect id="square" width="10" height="10"/>`
	for name, body := range map[string]string{
		"in defs":                    `<defs>` + square + `<use href="#square"/></defs>`,
		"in a group with no display": `<defs>` + square + `</defs><g display="none"><use href="#square"/></g>`,
		"in a symbol":                `<defs>` + square + `</defs><symbol><use href="#square"/></symbol>`,
	} {
		if covered := opacityAt(test, tenUnits(body), 10, 10, 5, 5); covered > 0 {
			test.Errorf("a use %s: the middle is %.2f covered, want nothing drawn", name, covered)
		}
	}
}

// An svg inside another places what it holds at its x and y, and lengths in percent inside it are
// shares of its own view box, not the root's.
func TestAnSVGInsideAnotherIsAViewportOfItsOwn(test *testing.T) {
	drawing := mustRead(test, document(`<svg x="4" y="2" width="10" height="10" viewBox="0 0 100 100">`+
		`<line x1="0" y1="0" x2="50%" y2="100%"/></svg>`))
	line := drawing.shapes[0]
	if start := placedEnd(line, 0); !near(start, point{4, 2}) {
		test.Errorf("the inner svg's line starts at %v, want its corner (4,2)", start)
	}
	if end := placedEnd(line, 1); !near(end, point{9, 12}) {
		test.Errorf("a line to (50%%, 100%%) of the inner view box ends at %v, want (9,12)", end)
	}
}

// An svg inside another is a viewport of its own: its view box is fitted into its width and
// height, and one of no size draws nothing, as the root's does. Read as a plain
// group, a square 160 units a side in an inner svg 8 units wide would cover all of a 16-unit icon
// instead of a quarter of it.
func TestAnSVGInsideAnSVGFitsItsViewBox(test *testing.T) {
	scaled := sixteenUnits(`<svg viewBox="0 0 160 160" width="8" height="8"><rect width="160" height="160"/></svg>`)
	if area, _ := coveredArea(test, scaled, 16); math.Abs(area-64) > 1 {
		test.Errorf("an inner svg 8 units a side covers %.1f pixels of 256; want 64", area)
	}
	empty := sixteenUnits(`<svg viewBox="0 0 0 16" width="16" height="16"><rect width="16" height="16"/></svg>`)
	if area, _ := coveredArea(test, empty, 16); area != 0 {
		test.Errorf("an inner svg with a view box of no width covers %.1f pixels", area)
	}
}

// An inner svg's view box that starts away from the origin shows what lies there, in the
// inner viewport: a square at (5,5) in a view box "5 5 10 10" fills the inner svg's top left.
func TestAnSVGInsideAnSVGShowsWhereItsViewBoxStarts(test *testing.T) {
	source := tenUnits(`<svg width="10" height="10" viewBox="5 5 10 10"><rect x="5" y="5" width="5" height="5"/></svg>`)
	if opacityAt(test, source, 10, 10, 2, 2) < 0.99 || opacityAt(test, source, 10, 10, 7, 7) > 0.01 {
		test.Error("a square at the inner view box's corner is not drawn at the inner svg's corner")
	}
}

// A view box of no width turns the drawing off, as SVG says ("a value of zero disables rendering
// of the element"), rather than being dropped for the document's width and height.
func TestAViewBoxOfNoWidthDrawsNothing(test *testing.T) {
	source := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 0 16" width="16" height="16"><rect width="16" height="16"/></svg>`
	if area, _ := coveredArea(test, source, 16); area != 0 {
		test.Errorf("a drawing with a view box of no width covers %.1f pixels", area)
	}
}

// A use costs what reading it takes, not what its shape is written with: a use that copied
// every attribute of the shape it names, 2,000 uses of a path of 2,000 attributes, 63 KB, would
// copy four million, and a shape of no steps (or a few) adds next to nothing to largestStepCount.
// The fuzz test's bound for a document of that size is about 68 MiB.
func TestAUseOfAShapeWithManyAttributesCostsNoMoreThanTheUse(test *testing.T) {
	const side = 2000
	var body strings.Builder
	body.WriteString(`<defs><path id="line" d="M0 0 L1 1"`)
	for attribute := range side {
		fmt.Fprintf(&body, ` data-%d="0"`, attribute)
	}
	body.WriteString(`/></defs>`)
	body.WriteString(strings.Repeat(`<use href="#line"/>`, side))
	source := []byte(sixteenUnits(body.String()))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	Read(source) // refused or read, what it costs is what is measured
	runtime.ReadMemStats(&after)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > fuzzersShare(len(source)) {
		test.Errorf("a document of %d KB made %d MiB", len(source)>>10, allocated>>20)
	}
}

// A document's area is its viewBox, or else its width and height, both: a width alone, or a
// height alone, is no area, and the document takes SVG's 300 by 150, as a browser does.
func TestADocumentWithoutAViewBoxNeedsBothItsWidthAndHeight(test *testing.T) {
	for _, each := range []struct {
		name string
		all  attributes
		want rectangle
	}{
		{"a viewBox", attributesWritten(map[string]string{"viewBox": "1 2 30 40", "width": "8", "height": "9"}), rectangle{1, 2, 30, 40}},
		{"a width and a height", attributesWritten(map[string]string{"width": "64", "height": "32"}), rectangle{0, 0, 64, 32}},
		{"a width alone", attributesWritten(map[string]string{"width": "64"}), rectangle{0, 0, 300, 150}},
		{"a height alone", attributesWritten(map[string]string{"height": "32"}), rectangle{0, 0, 300, 150}},
		{"neither", attributesWritten(map[string]string{}), rectangle{0, 0, 300, 150}},
	} {
		if got := viewBoxOf(&each.all); got != each.want {
			test.Errorf("%s: the area is %v, want %v", each.name, got, each.want)
		}
	}
}

// A use paints only a shape: a use that refers to itself, to another use, or along a chain of
// uses paints nothing and ends, where a reader that followed uses could loop or grow without end.
func TestAUseOfItselfOrOfAnotherUsePaintsNothingAndEnds(test *testing.T) {
	square := `<rect id="square" width="10" height="10"/>`
	for name, document := range map[string]string{
		"itself":         `<use id="loop" href="#loop"/>`,
		"another use":    `<defs>` + square + `<use id="copy" href="#square"/></defs><use href="#copy"/>`,
		"a chain of two": `<use id="first" href="#second"/><use id="second" href="#first"/>`,
		"nothing":        `<use href="#missing"/><use href=""/><use/>`,
	} {
		drawing, err := Read([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10">` + document + `</svg>`))
		if err != nil {
			test.Fatalf("%s: %v", name, err)
		}
		if len(drawing.shapes) != 0 {
			test.Errorf("a use of %s painted %d shapes", name, len(drawing.shapes))
		}
	}
}
