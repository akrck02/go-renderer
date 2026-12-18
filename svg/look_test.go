package svg

import (
	"bytes"
	"math"
	"reflect"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// hundredUnits wraps a body in a root whose view box is 100 units a side, so its diagonal over √2
// is 100 and a stroke's percent is that many units.
func hundredUnits(body string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">` + body + `</svg>`
}

// Every way SVG writes a number is read, as a stroke's width, in percent too: a leading or trailing
// point, a sign, an exponent in either case, and minus zero.
func TestEveryFormOfASVGNumberIsALength(test *testing.T) {
	for written, want := range map[string]float64{
		".5": 0.5, "5.": 5, "+5": 5, "1e3": 1000, "1E-2": 0.01, "-0": 0, "+.5": 0.5, "5px": 5,
		"1E-2%": 0.01, "1e1%": 10, ".5%": 0.5,
	} {
		drawn := mustRead(test, hundredUnits(`<path d="M0 0 H10" stroke="#000" stroke-width="`+written+`"/>`)).shapes[0]
		if drawn.strokeWidth != want {
			test.Errorf("stroke-width %q reads as %v, want %v", written, drawn.strokeWidth, want)
		}
	}
}

// What is not a number keeps the width before it, the initial 1: an exponent or a sign alone, two
// points, a sign in the middle, a number past what a float holds, and a hexadecimal one, which
// SVG's decimal numbers are not though strconv.ParseFloat takes it. A width may not be negative
// either: SVG refuses -.5e+1 and -10%.
func TestWhatIsNotASVGNumberIsNoLength(test *testing.T) {
	for _, written := range []string{"1e", "e1", ".", "+", "1..2", "1e2.5", "--1", "1+2", "1e999", "0x1p4", "0x1p4%",
		"-.5e+1", "-10%"} {
		drawn := mustRead(test, hundredUnits(`<path d="M0 0 H10" stroke="#000" stroke-width="`+written+`"/>`)).shapes[0]
		if drawn.strokeWidth != 1 {
			test.Errorf("stroke-width %q reads as %v, want the initial 1", written, drawn.strokeWidth)
		}
	}
}

// Numbers are read as SVG writes them: -0 is 0, .5e-3 is a number, and one past what a float
// holds (1e309) is not a length, so the rectangle it sizes is not drawn rather than drawn forever.
func TestNumbersAreReadAsSVGWritesThem(test *testing.T) {
	area, _ := coveredArea(test, sixteenUnits(`<rect x="-0" y=".5e-3" width="16" height="15.9995" fill="#f00"/>`), 16)
	if math.Abs(area-256) > 0.01 {
		test.Errorf("a rectangle at -0, .5e-3 covers %.3f pixels; want 256", area)
	}
	if area, _ := coveredArea(test, sixteenUnits(`<rect width="16" height="1e309"/>`), 16); area != 0 {
		test.Errorf("a rectangle 1e309 high covers %.1f pixels; want none", area)
	}
}

// SVG lengths may carry an absolute unit, in any case as CSS reads them: 1in is 96 user units, 1cm
// is 96/2.54, 1mm a tenth of that, 1pt is 96/72 and 1pc twelve points. Files exported from drawing
// programs and print tools write them; a rectangle 10mm wide is about 37.8 units, and fills a view
// box 10 units wide.
func TestALengthWithAnAbsoluteUnitIsReadInAnyCase(test *testing.T) {
	for _, side := range []string{"10mm", "1cm", "1in", "10pt", "1pc", "10MM", "1In", "10PT", "1PC", "1CM", "40PX"} {
		source := tenUnits(`<rect width="` + side + `" height="` + side + `"/>`)
		if covered := opacityAt(test, source, 10, 10, 5, 5); covered < 0.99 {
			test.Errorf("a square %s wide covers the middle %.2f, want it covered", side, covered)
		}
	}
}

// A dash pattern's lengths may carry units as any other length does: "4px 2px" is the pattern
// "4 2", and "1in 0.5in" is "96 48". Reading only the first number and repeating it turns a
// dash and a shorter gap into dashes and gaps of one length.
func TestADashPatternWithUnitsIsTheSamePatternInUserUnits(test *testing.T) {
	line := func(pattern string) []byte {
		source := `<svg viewBox="0 0 200 4"><path d="M0 2 H200" stroke="#000" stroke-width="2" stroke-dasharray="` + pattern + `"/></svg>`
		return mustRead(test, source).Picture(200, 4).Pixels.Pix
	}
	for written, plain := range map[string]string{"4px 2px": "4 2", "4px,2px": "4,2", "1in 0.5in": "96 48", "2pt 1pt": "2.6666666666666665 1.3333333333333333"} {
		if !bytes.Equal(line(written), line(plain)) {
			test.Errorf("the pattern %q is not drawn as %q", written, plain)
		}
	}
}

// A dash pattern with a negative length, or with no length at all, draws the stroke solid, as
// SVG says: a negative value is an error, and a sum of zero is as "none".
func TestADashPatternWithANegativeLengthOrNoLengthIsSolid(test *testing.T) {
	for _, pattern := range []string{"4 -1", "-4", "0", "0 0", "none"} {
		source := `<svg viewBox="0 0 20 20"><path d="M0 10 H20" stroke="#000" stroke-width="2" stroke-dasharray="` + pattern + `"/></svg>`
		if area, _ := coveredArea(test, source, 20); math.Abs(area-40) > 0.5 {
			test.Errorf("the pattern %q covers %.1f pixels of the line's 40, want it solid", pattern, area)
		}
	}
}

// A property whose value cannot be read is ignored, as CSS ignores an invalid value: the shape
// keeps what it had before, its group's or the default. Every bad value here, read as some value,
// would hide the square, or fill the ring by the rule its group does not say.
func TestAPropertyThatCannotBeReadKeepsTheValueBefore(test *testing.T) {
	ring := `d="M0 0 H4 V4 H0 Z M1 1 H3 V3 H1 Z"` // a square and one inside it, turning the same way
	cases := []struct {
		name, element string
		area          float64
	}{
		{"fill-rule", `<g fill-rule="evenodd"><path fill-rule="sideways" ` + ring + `/></g>`, 12},
		{"visibility", `<rect width="4" height="4" visibility="sometimes"/>`, 16},
		{"opacity", `<rect width="4" height="4" opacity="half"/>`, 16},
		{"a fallback that is a url", `<rect width="4" height="4" fill="url(#shade) url(#other)"/>`, 16},
		{"a stroke width of no number", `<g stroke-width="4"><path d="M0 2 H4" stroke="#000" stroke-width="fourmm" fill="none"/></g>`, 16},
		{"a stroke width past the largest", `<g stroke-width="4"><path d="M0 2 H4" stroke="#000" stroke-width="1e308in" fill="none"/></g>`, 16},
	}
	for _, each := range cases {
		source := `<svg viewBox="0 0 4 4">` + each.element + `</svg>`
		if area, _ := coveredArea(test, source, 4); math.Abs(area-each.area) > 0.5 {
			test.Errorf("%s: the shape covers %.1f pixels, want %v", each.name, area, each.area)
		}
	}
}

// A dash pattern that cannot be read is an invalid value, which CSS ignores: the stroke keeps the
// dashes it had before, its group's or none, as every other stroke property here keeps its value.
// So "4 x 2" is not dashes of 4, and "inherit", any other word or an empty value keeps the group's
// dashes; none can be read, and takes them away.
func TestADashPatternThatCannotBeReadKeepsTheOneBefore(test *testing.T) {
	line := func(group, own string) string {
		return `<svg viewBox="0 0 20 20"><g ` + group + `><path d="M0 10 H20" stroke="#000" stroke-width="2" ` + own + `/></g></svg>`
	}
	cases := []struct {
		name, source string
		solid        bool
	}{
		{"a bad item in the middle", line(``, `stroke-dasharray="4 x 2"`), true},
		{"a bad item at the end", line(``, `stroke-dasharray="4 2 x"`), true},
		{"inherit", line(`stroke-dasharray="4"`, `stroke-dasharray="inherit"`), false},
		{"a word", line(`stroke-dasharray="4"`, `stroke-dasharray="dotted"`), false},
		{"nothing", line(`stroke-dasharray="4"`, `stroke-dasharray=""`), false},
		{"none, which can be read", line(`stroke-dasharray="4"`, `stroke-dasharray="none"`), true},
	}
	for _, each := range cases {
		area, _ := coveredArea(test, each.source, 20)
		if solid := math.Abs(area-40) < 0.5; solid != each.solid {
			test.Errorf("%s: the line covers %.1f pixels of 40; solid %v, want %v", each.name, area, solid, each.solid)
		}
	}
}

// Opacities may be written in percent (SVG 2 takes them from CSS Color 4, an <alpha-value> is a
// number or a percentage): a square of opacity 50% is half seen, as one of 0.5 is, and so is a
// gradient's stop of opacity 50%.
func TestAnOpacityInPercentIsAShare(test *testing.T) {
	for _, name := range []string{"opacity", "fill-opacity", "stroke-opacity"} {
		drawn := mustRead(test, hundredUnits(`<rect width="10" height="10" stroke="#000" `+name+`="50%"/>`)).shapes[0]
		if read := map[string]float64{"opacity": drawn.opacity, "fill-opacity": drawn.fillOpacity, "stroke-opacity": drawn.strokeOpacity}[name]; read != 0.5 {
			test.Errorf("%s 50%% reads as %v, want 0.5", name, read)
		}
	}
	faded := mustRead(test, hundredUnits(`<linearGradient id="fade"><stop stop-color="#000" stop-opacity="50%"/></linearGradient>`+
		`<rect width="10" height="10" fill="url(#fade)"/>`)).shapes[0]
	if faded.fill.colour[3] != 0.5 {
		test.Errorf("a stop of opacity 50%% paints an alpha of %v, want 0.5", faded.fill.colour[3])
	}
}

// Fills and strokes default as SVG says: a black fill, no stroke, a stroke one unit wide.
func TestColoursDefaultAndReadAsSVGWritesThem(test *testing.T) {
	plain := mustRead(test, document(`<path d="M0 0 L1 1"/>`)).shapes[0]
	if plain.fill.colour != draw2d.MustHex("#000000") || plain.stroke.visible() || plain.strokeWidth != 1 {
		test.Errorf("a path with no paint is %+v, want a black fill and no stroke", plain.look)
	}
	short := mustRead(test, document(`<path fill="#f80" fill-opacity="0.5" d="M0 0 L1 1"/>`)).shapes[0]
	if want := draw2d.MustHex("#ff8800").WithAlpha(0.5); short.fill.colour != want {
		test.Errorf("#f80 at half opacity reads as %v, want %v", short.fill.colour, want)
	}
}

// A colour of three, four, six or eight hex digits is read as CSS Color 4 (which SVG 2 takes its
// colours from) says: four digits are #rgba as eight are #rrggbbaa, so a square filled "#f008" is
// red, half seen, not the black every shape starts with when its fill cannot be read.
func TestAColourOfThreeFourSixOrEightDigitsIsRead(test *testing.T) {
	for fill, want := range map[string][4]uint8{"#f00": {255, 0, 0, 255}, "#f008": {255, 0, 0, 136},
		"#ff0000": {255, 0, 0, 255}, "#ff000088": {255, 0, 0, 136}} {
		if _, middle := coveredArea(test, sixteenUnits(`<rect width="16" height="16" fill="`+fill+`"/>`), 16); middle != want {
			test.Errorf("%s paints %v; want %v", fill, middle, want)
		}
	}
}

func TestAColourIsReadOnlyWithItsHash(test *testing.T) {
	for _, value := range []string{"add", "beef00"} {
		if _, _, found := readPaint(value); found {
			test.Errorf("%q, with no #, reads as a colour", value)
		}
	}
}

func TestCurrentColourIsBlackForAnIconOnItsOwn(test *testing.T) {
	picture := pictureOf(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="currentColor"/></svg>`, 10)
	if got := picture.Pixels.NRGBAAt(5, 5); got.R != 0 || got.G != 0 || got.B != 0 || got.A != 255 {
		test.Fatalf("got %v", got)
	}
}

func TestAStyleAttributeColoursAShape(test *testing.T) {
	picture := pictureOf(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" style="fill:#ff0000"/></svg>`, 10)
	if got := picture.Pixels.NRGBAAt(5, 5); got.R != 255 || got.G != 0 || got.A != 255 {
		test.Fatalf("got %v; want the red its style gives", got)
	}
}

// visibility: collapse hides a shape as hidden does (SVG draws no table rows to collapse).
func TestAShapeOfCollapsedVisibilityIsNotDrawn(test *testing.T) {
	if area, _ := coveredArea(test, `<svg viewBox="0 0 10 10"><rect width="10" height="10" visibility="collapse"/></svg>`, 10); area != 0 {
		test.Errorf("a collapsed square covers %.1f pixels, want none", area)
	}
}

// Opacity fades what it is on, and a group's fades what the group holds.
func TestOpacityFadesAShapeAndWhatAGroupHolds(test *testing.T) {
	alone := tenUnits(`<rect width="10" height="10" opacity="0.5"/>`)
	inGroup := tenUnits(`<g opacity="0.5"><rect width="10" height="10" fill-opacity="0.5"/></g>`)
	if got := opacityAt(test, alone, 10, 10, 5, 5); got < 0.48 || got > 0.52 {
		test.Errorf("a shape at half opacity covers %.2f", got)
	}
	if got := opacityAt(test, inGroup, 10, 10, 5, 5); got < 0.23 || got > 0.27 {
		test.Errorf("a half-faded fill in a half-faded group covers %.2f, want a quarter", got)
	}
}

func TestAGroupsFillAndStrokeOpacityReachItsShapes(test *testing.T) {
	picture := pictureOf(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20">
		<g fill-opacity="0.5" stroke-opacity="0.5"><rect width="20" height="8" fill="#ff0000"/>
		<path d="M0 15 H20" stroke="#0000ff" stroke-width="4"/></g></svg>`, 20)
	if fill, stroke := alphaAt(picture, 10, 4), alphaAt(picture, 10, 15); fill != 128 || stroke != 128 {
		test.Fatalf("the fill shows at %d and the stroke at %d; want half, 128, each", fill, stroke)
	}
}

// Shapes painted alike share one look, so two looks that differ in any property must not be
// taken for the same: a property added to look and forgotten by sameAs would paint one shape
// with its neighbour's.
func TestLooksThatDifferInAnyPropertyAreNotTheSame(test *testing.T) {
	plain := startingLook
	if !plain.sameAs(&startingLook) {
		test.Fatal("a look is not the same as itself")
	}
	fields := reflect.ValueOf(&plain).Elem()
	for index := range fields.NumField() {
		changed := startingLook
		differentFrom(writable(reflect.ValueOf(&changed).Elem().Field(index)))
		if changed.sameAs(&startingLook) {
			test.Errorf("a look with another %s is taken for the same", fields.Type().Field(index).Name)
		}
	}
}

// differentFrom changes a value, whatever its kind, to one it was not.
func differentFrom(value reflect.Value) {
	switch value.Kind() {
	case reflect.Struct:
		differentFrom(writable(value.Field(0)))
	case reflect.Array:
		differentFrom(value.Index(0))
	case reflect.Slice:
		value.Set(reflect.Append(value, reflect.Zero(value.Type().Elem())))
	case reflect.String:
		value.SetString(value.String() + "x")
	case reflect.Bool:
		value.SetBool(!value.Bool())
	case reflect.Int:
		value.SetInt(value.Int() + 1)
	case reflect.Float32, reflect.Float64:
		value.SetFloat(value.Float() + 1)
	}
}

// writable is a field reflection may set, though it is unexported.
func writable(field reflect.Value) reflect.Value {
	return reflect.NewAt(field.Type(), field.Addr().UnsafePointer()).Elem()
}
