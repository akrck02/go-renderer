package svg

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/akrck02/go-renderer/draw2d"
)

// lineCap is how a stroke's open ends are drawn.
type lineCap int

const (
	buttCap   lineCap = iota // cut square at the end
	roundCap                 // a half circle past the end
	squareCap                // a half square past the end
)

// lineJoin is how a stroke turns a corner.
type lineJoin int

const (
	miterJoin lineJoin = iota // the two edges carried on to a point, cut off past the miter limit
	roundJoin                 // a round corner
	bevelJoin                 // the corner cut straight across
)

// paint is what fills or strokes a shape: a colour, or a gradient met by its id, drawn plain.
type paint struct {
	colour    draw2d.Color // with a reference, what is painted when it is not found
	reference string       // the id in a url(#id), until it is found
}

// visible tells whether the paint draws anything.
func (fill paint) visible() bool { return fill.colour[3] > 0 || fill.reference != "" }

// look is how a shape is painted, passed from a group to what it holds.
type look struct {
	fill, stroke                        paint
	strokeWidth, miterLimit             float64
	cap                                 lineCap
	join                                lineJoin
	evenOdd                             bool
	opacity, fillOpacity, strokeOpacity float64
	// dashes are the lengths of a dashed stroke's dashes and gaps, one after the other; none for
	// a whole stroke. dashOffset is how far into them the stroke starts.
	dashes     []float64
	dashOffset float64
	// percents are the stroke's lengths written in percent, kept as written until a shape is drawn
	percents strokePercents
	// invisible is visibility hidden: unlike display none, what it holds may show itself again
	invisible bool
}

// strokePercents are a stroke's width, dashes and dash offset as written in percent, or empty when
// not. They are shares of the viewport the shape is drawn in, which may be an inner svg's and not
// that of the group that wrote them, as CSS inherits them as percentages.
type strokePercents struct{ width, dashes, offset string }

// startingLook is how SVG paints a shape that says nothing: filled black, not stroked.
var startingLook = look{
	fill: paint{colour: draw2d.Color{0, 0, 0, 1}}, strokeWidth: 1, miterLimit: 4,
	opacity: 1, fillOpacity: 1, strokeOpacity: 1,
}

// with is the look changed by an element's attributes and its style; unknown values are ignored,
// so the look from its group stays.
func (shown look) with(all *attributes) look {
	for index, name := range knownNames {
		if all.given&(1<<index) != 0 {
			shown.set(name, strings.TrimSpace(all.values[index]))
		}
	}
	return shown
}

// set changes one property of the look, and tells whether it could read the value: one it cannot
// read changes nothing. A name the look does not hold is read by others: set takes it as read.
func (shown *look) set(name, value string) bool {
	if strings.HasPrefix(name, "stroke-") {
		return shown.setStroke(name, value)
	}
	switch name {
	case "fill", "stroke":
		colour, reference, found := readPaint(value)
		if found {
			*shown.paintNamed(name) = paint{colour: colour, reference: reference}
		}
		return found
	case "fill-rule":
		found := value == "evenodd" || value == "nonzero"
		if found {
			shown.evenOdd = value == "evenodd"
		}
		return found
	case "visibility":
		found := value == "hidden" || value == "collapse" || value == "visible"
		if found {
			shown.invisible = value != "visible"
		}
		return found
	case "opacity":
		share, found := readAlpha(value, 1)
		shown.opacity *= share // a group's opacity fades what it holds
		return found
	case "fill-opacity":
		var found bool
		shown.fillOpacity, found = readAlpha(value, shown.fillOpacity)
		return found
	}
	return true
}

// setStroke applies one of the stroke's own properties, those named stroke-something, and tells
// whether it could read the value.
func (shown *look) setStroke(name, value string) bool {
	switch name {
	case "stroke-width":
		return shown.setStrokeWidth(value)
	case "stroke-miterlimit":
		limit, found := userUnits(value)
		if found {
			shown.miterLimit = limit
		}
		return found
	case "stroke-linecap":
		cap, found := lineCaps[value]
		if found {
			shown.cap = cap
		}
		return found
	case "stroke-linejoin":
		join, found := lineJoins[value]
		if found {
			shown.join = join
		}
		return found
	case "stroke-dasharray":
		return shown.setDashes(value)
	case "stroke-dashoffset":
		var found bool
		shown.dashOffset, shown.percents.offset, found = lengthOrPercent(value, shown.dashOffset, shown.percents.offset)
		return found
	case "stroke-opacity":
		var found bool
		shown.strokeOpacity, found = readAlpha(value, shown.strokeOpacity)
		return found
	}
	return true
}

// setStrokeWidth reads a stroke's width, a length or a percent, and tells whether it could: SVG
// refuses a negative width, which keeps the width before.
func (shown *look) setStrokeWidth(value string) bool {
	width, percent, found := lengthOrPercent(value, shown.strokeWidth, shown.percents.width)
	share, _ := decimal(strings.TrimSuffix(percent, "%"))
	found = found && width >= 0 && share >= 0
	if found {
		shown.strokeWidth, shown.percents.width = width, percent
	}
	return found
}

// setDashes reads a stroke's dash pattern, in lengths or in percent, and tells whether it could:
// what cannot be read keeps the dashes before.
func (shown *look) setDashes(value string) bool {
	if strings.Contains(value, "%") {
		shown.dashes, shown.percents.dashes = nil, value
		return true
	}
	lengths, found := dashes(value)
	if found {
		shown.dashes, shown.percents.dashes = lengths, ""
	}
	return found
}

func (shown *look) paintNamed(name string) *paint {
	if name == "stroke" {
		return &shown.stroke
	}
	return &shown.fill
}

// lineCaps and lineJoins are the caps and joins by their names in SVG; a word not here, as
// "inherit", leaves the one before.
var (
	lineCaps  = map[string]lineCap{"butt": buttCap, "round": roundCap, "square": squareCap}
	lineJoins = map[string]lineJoin{"miter": miterJoin, "round": roundJoin, "bevel": bevelJoin}
)

// colourNames are the few colours written by name that icons use; the rest of CSS's are left out.
var colourNames = map[string]draw2d.Color{
	"black": {0, 0, 0, 1}, "white": {1, 1, 1, 1}, "none": {}, "transparent": {},
	"currentColor": {0, 0, 0, 1}, // the colour of the text around, which an icon on its own has not: black
}

// readPaint reads a fill or a stroke: a colour by name, #rgb, #rgba, #rrggbb, #rrggbbaa, or
// url(#id) with, after it, the colour to paint when the id is not found (none when not given).
func readPaint(value string) (draw2d.Color, string, bool) {
	if colour, found := colourNames[value]; found {
		return colour, "", true
	}
	if inside, found := strings.CutPrefix(value, "url("); found {
		return readReference(inside)
	}
	if !strings.HasPrefix(value, "#") { // ParseHex would take "add" without one
		return draw2d.Color{}, "", false
	}
	colour, err := draw2d.ParseHex(value)
	return colour, "", err == nil
}

// readReference reads what follows "url(" in a paint: the id up to the bracket that closes it,
// then a fallback colour, if any ("url(#shade) #00ff00").
func readReference(inside string) (draw2d.Color, string, bool) {
	reference, fallback, closed := strings.Cut(inside, ")")
	if !closed {
		reference = inside // a url left open runs to the end, as CSS reads it
	}
	reference = strings.Trim(strings.TrimSpace(reference), `"'#`)
	fallback = strings.TrimSpace(fallback)
	if fallback == "" {
		return draw2d.Color{}, reference, true
	}
	colour, nested, found := readPaint(fallback)
	return colour, reference, found && nested == "" // a fallback is a colour, not another url
}

// resolvedIn is the look with its stroke's lengths in percent written as numbers, shares of the
// diagonal over √2 of the view box the shape is drawn in, as SVG says.
func (shown look) resolvedIn(box rectangle) look {
	side, written := math.Hypot(box.width, box.height)/math.Sqrt2, shown.percents
	shown.percents = strokePercents{}
	if written.width != "" {
		shown.strokeWidth = length(resolvedPercent(written.width, side), shown.strokeWidth)
	}
	if written.dashes != "" {
		shown.dashes, _ = dashes(resolvedList(written.dashes, side)) // unreadable is no dashes: those before were dropped when the percent was written
	}
	if written.offset != "" {
		shown.dashOffset = length(resolvedPercent(written.offset, side), shown.dashOffset)
	}
	return shown
}

// sameAs says whether two looks paint alike.
func (shown *look) sameAs(other *look) bool {
	return shown.fill == other.fill && shown.stroke == other.stroke &&
		shown.strokeWidth == other.strokeWidth && shown.miterLimit == other.miterLimit &&
		shown.cap == other.cap && shown.join == other.join && shown.evenOdd == other.evenOdd &&
		shown.opacity == other.opacity && shown.fillOpacity == other.fillOpacity &&
		shown.strokeOpacity == other.strokeOpacity && slices.Equal(shown.dashes, other.dashes) &&
		shown.dashOffset == other.dashOffset && shown.percents == other.percents && shown.invisible == other.invisible
}

// lengthOrPercent reads a length that may be written in percent: a number, or the percent kept
// as written, and tells whether it is either. What is neither keeps the number and the percent
// before.
func lengthOrPercent(value string, number float64, percent string) (float64, string, bool) {
	if share, isPercent := strings.CutSuffix(value, "%"); isPercent {
		if _, found := decimal(share); found {
			return number, value, true
		}
		return number, percent, false
	}
	if read, found := userUnits(value); found {
		return read, "", true
	}
	return number, percent, false
}

// dashLengths reads a dash pattern's lengths, separated by commas or spaces, each in user units
// (userUnits: "4px 2px" is 4 and 2), and tells whether it could read them all.
func dashLengths(value string) ([]float64, bool) {
	var lengths []float64
	for _, item := range strings.FieldsFunc(value, isListSeparator) {
		read, found := userUnits(item)
		if !found {
			return nil, false
		}
		lengths = append(lengths, read)
	}
	return lengths, len(lengths) > 0
}

// isListSeparator tells whether a character separates the items of a list of lengths.
func isListSeparator(letter rune) bool { return letter == ',' || unicode.IsSpace(letter) }

// alpha reads an opacity: a number, or a percentage of a whole one (50% is 0.5), as CSS writes
// an alpha value; what is neither keeps the value before.
func alpha(value string, otherwise float64) float64 {
	share, _ := readAlpha(value, otherwise)
	return share
}

// readAlpha reads an opacity as alpha does, and tells whether it could.
func readAlpha(value string, otherwise float64) (float64, bool) {
	if share, isPercent := strings.CutSuffix(value, "%"); isPercent {
		number, found := decimal(share)
		if !found {
			return otherwise, false
		}
		return number / 100, true
	}
	number, found := userUnits(value)
	if !found {
		return otherwise, false
	}
	return number, true
}

// length reads a number, with "px" after it or not; what is not one keeps the value before.
func length(value string, otherwise float64) float64 {
	if number, found := userUnits(value); found {
		return number
	}
	return otherwise
}

// userUnitsPerInch is how many user units (CSS pixels) an inch is, as CSS fixes it.
const userUnitsPerInch = 96

// absoluteUnits are the user units in one of each absolute unit a length may be written in, as
// CSS defines them from the inch: drawing programs and print tools write millimetres and points.
var absoluteUnits = map[string]float64{
	"px": 1,
	"in": userUnitsPerInch,
	"cm": userUnitsPerInch / 2.54,
	"mm": userUnitsPerInch / 25.4,
	"pt": userUnitsPerInch / 72.0,
	"pc": userUnitsPerInch / 6.0, // a pica is twelve points
}

// userUnits reads a length as a number of user units: a number alone, or one followed by an
// absolute unit (absoluteUnits).
func userUnits(value string) (float64, bool) {
	if number, found := decimal(value); found {
		return number, true
	}
	if len(value) < len("px") {
		return 0, false
	}
	unit, found := absoluteUnits[strings.ToLower(value[len(value)-len("px"):])] // CSS units ignore case: 10MM
	if !found {
		return 0, false
	}
	number, found := decimal(value[:len(value)-len("px")])
	return number * unit, found && isFinite(number*unit)
}

// decimal reads a number as SVG writes one: decimal digits, a sign, a point and an exponent.
// strconv.ParseFloat takes more, which no length is: "0x1p4", "NaN", "Inf", and 1e999 as infinity.
func decimal(text string) (float64, bool) {
	if text == "" || strings.Trim(text, "0123456789+-.eE") != "" {
		return 0, false
	}
	number, err := strconv.ParseFloat(text, 64)
	return number, err == nil && isFinite(number)
}

// dashes reads a stroke's dashes: none, or lengths that are not all zero. An odd count is
// repeated, as SVG says, so that dashes and gaps take turns. It tells whether it could read the
// value: a bad item ("4 x 2") or a word other than none ("inherit") cannot be read.
func dashes(value string) ([]float64, bool) {
	if value == "none" {
		return nil, true
	}
	lengths, readable := dashLengths(value)
	if !readable {
		return nil, false
	}
	total := 0.0
	for _, each := range lengths {
		if each < 0 {
			return nil, true
		}
		total += each
	}
	if total == 0 {
		return nil, true
	}
	if len(lengths)%2 == 1 {
		lengths = append(lengths, lengths...)
	}
	return lengths, true
}
