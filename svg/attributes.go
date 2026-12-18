package svg

import (
	"encoding/xml"
	"strings"
)

// knownNames are the attributes and style properties the reader reads: an element's own, its
// geometry, its look and a gradient stop's. The rest are not kept: a million elements of one
// attribute each took a map apiece, a third of what reading them allocated.
var knownNames = [...]string{
	"id", "href", "transform", "display",
	"d", "points", "viewBox", "preserveAspectRatio", "x", "y", "cx", "cy", "x1", "x2", "y1", "y2", "width", "height", "rx", "ry", "r",
	"fill", "stroke", "fill-rule", "visibility", "opacity", "fill-opacity", "stroke-width", "stroke-miterlimit",
	"stroke-linecap", "stroke-linejoin", "stroke-dasharray", "stroke-dashoffset", "stroke-opacity",
	"stop-color", "stop-opacity",
}

// knownIndexes are the places of knownNames in attributes, by name.
var knownIndexes = indexesOf(knownNames[:])

// indexesOf are the places of names in their list, by name.
func indexesOf(names []string) map[string]int {
	indexes := make(map[string]int, len(names))
	for index, name := range names {
		indexes[name] = index
	}
	return indexes
}

// attributes are an element's known attributes, its style's properties among them. They are a
// value: a copy, as a use's geometry or a kept definition, never changes the element's.
type attributes struct {
	values [len(knownNames)]string
	given  uint64 // a bit for each name written, in the order of knownNames, even with no value
}

// attributesOf are an element's known attributes, the properties of its style winning over
// attributes of the same name as CSS says.
func attributesOf(element xml.StartElement) attributes {
	var all attributes
	style := ""
	for _, attribute := range element.Attr {
		if attribute.Name.Local == "style" {
			style = attribute.Value
		}
		all.set(attribute.Name.Local, attribute.Value)
	}
	for declaration := range strings.SplitSeq(style, ";") {
		name, value, found := strings.Cut(declaration, ":")
		name, value = strings.TrimSpace(name), withoutImportant(strings.TrimSpace(value))
		if found && isReadableStyle(name, value) { // CSS drops the rest, leaving the attribute under it
			all.set(name, value)
		}
	}
	return all
}

// withoutImportant is a style value without the "!important" after it, written in any case as
// CSS keywords are, which only says the declaration wins over others: the reader lets every style
// declaration win already.
func withoutImportant(value string) string {
	const marker = "important"
	if len(value) < len(marker) || !strings.EqualFold(value[len(value)-len(marker):], marker) {
		return value
	}
	rest := strings.TrimSpace(value[:len(value)-len(marker)])
	if !strings.HasSuffix(rest, "!") {
		return value
	}
	return strings.TrimSpace(strings.TrimSuffix(rest, "!"))
}

// attributeOnlyNames are the known names that are no CSS property, so a style cannot set them: an
// element's identity and references, a line's ends, a polygon's points and a view box. transform
// is a CSS property too, but in CSS's own syntax (rotate(45deg)), which the reader does not read.
var attributeOnlyNames = map[string]bool{
	"id": true, "href": true, "transform": true, "points": true, "viewBox": true, "preserveAspectRatio": true,
	"x1": true, "x2": true, "y1": true, "y2": true,
}

// isReadableStyle says whether CSS keeps a style declaration: one of a property its reader can
// read. CSS drops the rest, so the attribute under it still counts.
func isReadableStyle(name, value string) bool {
	probe := startingLook
	_, isLength := percentAxes[name] // a geometry length, in user units or in percent
	switch {
	case attributeOnlyNames[name] || value == "" || !probe.set(name, value):
		return false
	case isLength:
		_, _, found := lengthOrPercent(value, 0, "")
		return found
	case name == "stop-color":
		_, _, found := readPaint(value)
		return found
	case name == "stop-opacity":
		_, found := readAlpha(value, 1)
		return found
	}
	return true
}

// set writes a known attribute; one the reader does not know is not kept.
func (all *attributes) set(name, value string) {
	if index, known := knownIndexes[name]; known {
		all.values[index] = value
		all.given |= 1 << index
	}
}

// get is an attribute's value, "" when it is not written or not known.
func (all *attributes) get(name string) string {
	index, known := knownIndexes[name]
	if !known {
		return ""
	}
	return all.values[index]
}

// has says whether an attribute is written, even with no value.
func (all *attributes) has(name string) bool {
	index, known := knownIndexes[name]
	return known && all.given&(1<<index) != 0
}

// number is an attribute read as a number, 0 when it is missing or not one.
func (all *attributes) number(name string) float64 { return length(all.get(name), 0) }
