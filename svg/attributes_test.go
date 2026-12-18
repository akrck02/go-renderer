package svg

import (
	"encoding/xml"
	"testing"
)

// attributesWritten are the attributes of an element written with these names and values.
func attributesWritten(pairs map[string]string) attributes {
	var all attributes
	for name, value := range pairs {
		all.set(name, value)
	}
	return all
}

// A style's properties win over attributes of the same name, wherever the style is written,
// as CSS says; what the reader does not know is not kept, and an empty attribute is still given.
func TestAStyleWinsOverAttributesAndUnknownNamesAreNotKept(test *testing.T) {
	element := xml.StartElement{Attr: []xml.Attr{
		{Name: xml.Name{Local: "style"}, Value: " fill : #f00 ;"},
		{Name: xml.Name{Local: "fill"}, Value: "#00f"},
		{Name: xml.Name{Local: "rx"}, Value: ""},
		{Name: xml.Name{Local: "class"}, Value: "big"},
	}}
	all := attributesOf(element)
	if fill := all.get("fill"); fill != "#f00" {
		test.Errorf("the fill is %q, want the style's #f00", fill)
	}
	if !all.has("rx") || all.has("ry") {
		test.Errorf("given rx %v and ry %v; want true and false", all.has("rx"), all.has("ry"))
	}
	if all.has("class") || all.get("class") != "" {
		test.Error("an attribute the reader does not know was kept")
	}
}

// redAtTheMiddle tells whether a ten-unit document drawn ten pixels a side is red in its middle.
func redAtTheMiddle(test *testing.T, document string) bool {
	test.Helper()
	got := pictureOf(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10">`+document+`</svg>`, 10).Pixels.NRGBAAt(5, 5)
	return got.R == 255 && got.G == 0 && got.B == 0 && got.A == 255
}

// A style declaration may be marked !important, in any case as CSS keywords are, as stylesheets
// exported from design tools often are: it is the same value, winning over the rest. Read whole, "#ff0000 !important" would be no
// colour, and the shape would be painted black.
func TestAStyleDeclarationMarkedImportantIsRead(test *testing.T) {
	for _, style := range []string{"fill: #ff0000 !important", "fill:#ff0000!important", "fill: #ff0000 ! important", "fill: #ff0000 !IMPORTANT"} {
		if !redAtTheMiddle(test, `<rect width="10" height="10" fill="#0000ff" style="`+style+`"/>`) {
			test.Errorf("style %q does not paint red", style)
		}
	}
}

// CSS drops a declaration it cannot read, so what is under it still counts: here the shape's own
// fill attribute. Written over the attribute of its name, an empty or unknown value would wipe out
// the red attribute and the shape would be painted black. "important" with no "!" is no marker
// but a word that spoils the colour.
func TestAStyleDeclarationThatCannotBeReadLeavesTheAttributeUnderIt(test *testing.T) {
	for _, style := range []string{"fill:", "fill: ", "fill: bogus", "fill: #12", "fill: #00ff00 important"} {
		if !redAtTheMiddle(test, `<rect width="10" height="10" fill="#ff0000" style="`+style+`"/>`) {
			test.Errorf("style %q hides the red fill attribute", style)
		}
	}
}

// Every property's declaration is dropped when its reader cannot read it, not only a paint's: a
// width, a height or a radius that is no length leaves the shape's own attribute.
func TestAnyStyleDeclarationThatCannotBeReadLeavesTheAttributeUnderIt(test *testing.T) {
	for _, shape := range []string{
		`<rect width="10" height="10" fill="#ff0000" style="width: wide"/>`,
		`<rect width="10" height="10" fill="#ff0000" style="height: 10 apples"/>`,
		`<circle cx="5" cy="5" r="5" fill="#ff0000" style="r: big"/>`,
	} {
		if !redAtTheMiddle(test, shape) {
			test.Errorf("%s lost its attribute to a style it cannot read", shape)
		}
	}
}

// The same holds for each property of a look: a style the reader cannot read draws the shape just
// as its attribute alone does. Each attribute differs from SVG's default, so a style that wiped it
// out would show. An empty display is dropped too, so the attribute still hides the shape.
func TestEveryLooksStyleThatCannotBeReadDrawsAsItsAttributeAlone(test *testing.T) {
	corner := func(attributes string) string {
		return `<svg viewBox="0 0 20 20"><path d="M2 18 L10 2 L18 18" fill="none" stroke="#000" stroke-width="3" ` + attributes + `/></svg>`
	}
	stop := func(attributes string) string {
		return `<svg viewBox="0 0 20 20"><linearGradient id="shade"><stop ` + attributes + `/></linearGradient>` +
			`<rect width="20" height="20" fill="url(#shade)"/></svg>`
	}
	cases := map[string][2]string{
		"a cap":         {corner(`stroke-linecap="round" style="stroke-linecap: bogus"`), corner(`stroke-linecap="round"`)},
		"a join":        {corner(`stroke-linejoin="round" style="stroke-linejoin: bogus"`), corner(`stroke-linejoin="round"`)},
		"a miter limit": {corner(`stroke-miterlimit="1" style="stroke-miterlimit: high"`), corner(`stroke-miterlimit="1"`)},
		"a visibility":  {corner(`visibility="collapse" style="visibility: gone"`), corner(`visibility="collapse"`)},
		"a display":     {corner(`display="none" style="display:"`), corner(`display="none"`)},
		"a stop colour": {stop(`stop-color="#0000ff" style="stop-color: nonsense"`), stop(`stop-color="#0000ff"`)},
		"a stop opacity": {stop(`stop-color="#0000ff" stop-opacity="0.5" style="stop-opacity: half"`),
			stop(`stop-color="#0000ff" stop-opacity="0.5"`)},
	}
	for name, sources := range cases {
		styledArea, styledMiddle := coveredArea(test, sources[0], 40)
		area, middle := coveredArea(test, sources[1], 40)
		if styledArea != area || styledMiddle != middle {
			test.Errorf("%s: styled it covers %.1f pixels, %v in the middle; alone %.1f, %v", name, styledArea, styledMiddle, area, middle)
		}
	}
}

// Only CSS properties can be styled: an element's id and references, a line's ends, a polygon's
// points, its transform and a view box are attributes alone, so a style naming them changes
// nothing, as in a browser. Each document draws as it does without the style.
func TestAStyleCannotSetWhatIsNoCSSProperty(test *testing.T) {
	picture := func(root, inside string) string { return `<svg viewBox="0 0 20 20" ` + root + `>` + inside + `</svg>` }
	defined := `<defs><rect id="square" width="10" height="10"/><circle id="dot" cx="15" cy="15" r="5"/></defs>`
	line := func(style string) string {
		return picture(``, `<line x1="0" y1="10" x2="20" y2="10" stroke="#000" stroke-width="4" `+style+`/>`)
	}
	cases := map[string][2]string{
		"x1":   {line(`style="x1: 15"`), line(``)},
		"x2":   {line(`style="x2: 5"`), line(``)},
		"y1":   {line(`style="y1: 0"`), line(``)},
		"y2":   {line(`style="y2: 0"`), line(``)},
		"href": {picture(``, defined+`<use href="#square" style="href: #dot"/>`), picture(``, defined+`<use href="#square"/>`)},
		"id": {picture(``, `<defs><rect id="square" width="10" height="10" style="id: other"/></defs><use href="#square"/>`),
			picture(``, `<defs><rect id="square" width="10" height="10"/></defs><use href="#square"/>`)},
		"points": {picture(``, `<polygon points="0 0 20 0 0 20" style="points: 0 0"/>`), picture(``, `<polygon points="0 0 20 0 0 20"/>`)},
		"transform": {picture(``, `<rect width="10" height="10" transform="translate(10 10)" style="transform: none"/>`),
			picture(``, `<rect width="10" height="10" transform="translate(10 10)"/>`)},
		"viewBox": {picture(`style="viewBox: 0 0 40 40"`, `<rect width="10" height="10"/>`), picture(``, `<rect width="10" height="10"/>`)},
		"preserveAspectRatio": {`<svg viewBox="0 0 20 10" style="preserveAspectRatio: none"><rect width="10" height="10"/></svg>`,
			`<svg viewBox="0 0 20 10"><rect width="10" height="10"/></svg>`},
	}
	for name, sources := range cases {
		styledArea, styledMiddle := coveredArea(test, sources[0], 40)
		area, middle := coveredArea(test, sources[1], 40)
		if styledArea != area || styledMiddle != middle {
			test.Errorf("%s in a style: it covers %.1f pixels, %v in the middle; without it %.1f, %v", name, styledArea, styledMiddle, area, middle)
		}
	}
}

// A dash pattern in percent can be read, though only where the shape is drawn: written in a
// style, it dashes the stroke as the same pattern written as an attribute does.
func TestADashPatternInPercentInAStyleDashesTheStroke(test *testing.T) {
	line := func(attributes string) string {
		return `<svg viewBox="0 0 20 20"><path d="M0 10 H20" stroke="#000" stroke-width="2" ` + attributes + `/></svg>`
	}
	styledArea, _ := coveredArea(test, line(`style="stroke-dasharray: 10%"`), 20)
	area, _ := coveredArea(test, line(`stroke-dasharray="10%"`), 20)
	if styledArea != area || area > 30 {
		test.Errorf("a dash pattern of 10%% covers %.1f pixels written in a style and %.1f as an attribute, of 40 solid", styledArea, area)
	}
}

// A style property's name is read as CSS reads it, around its spaces, and a declaration left
// without a colon or empty between semicolons is skipped without spoiling the next.
func TestAStylesStraySpacesAndSemicolonsSpoilNothing(test *testing.T) {
	for _, style := range []string{" fill : #ff0000 ", ";;fill:#ff0000;;", "stroke; fill:#ff0000", "fill:#ff0000;"} {
		if !redAtTheMiddle(test, `<rect width="10" height="10" fill="#0000ff" style="`+style+`"/>`) {
			test.Errorf("style %q does not paint red", style)
		}
	}
}

// A path whose style says d: none has no outline, as CSS reads it: the path is not drawn, and the
// rest of the document is read and drawn as ever.
func TestAPathStyledWithNoOutlineIsNotDrawnAndSpoilsNothing(test *testing.T) {
	document := `<path d="M0 0H10V10H0Z" fill="#0000ff" style="d: none"/><rect width="10" height="10" fill="#ff0000"/>` +
		`<path d="M0 0H10V10H0Z" fill="#0000ff" style="d: none"/>`
	if !redAtTheMiddle(test, document) {
		test.Error("the paths with no outline were drawn, or the document was refused")
	}
}
