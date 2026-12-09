package svg

import (
	"math"
	"strconv"
	"strings"
)

// percentAxes are the lengths that may be written in percent, and what they are a share of: the
// view box's width (0), its height (1), or its diagonal over √2 (2), as SVG says. The stroke's
// lengths are left to the look, which reads them where the shape is drawn.
var percentAxes = map[string]int{
	"x": 0, "cx": 0, "x1": 0, "x2": 0, "width": 0, "rx": 0,
	"y": 1, "cy": 1, "y1": 1, "y2": 1, "height": 1, "ry": 1,
	"r": 2,
}

// geometryIn is an element's geometry: its attributes with its lengths in percent written as
// numbers, shares of a view box. It is a copy, so a shape every use shares stays as written.
func geometryIn(all *attributes, box rectangle) attributes {
	geometry := *all
	if !hasPercentLength(all) {
		return geometry
	}
	sides := [3]float64{box.width, box.height, math.Hypot(box.width, box.height) / math.Sqrt2}
	for name, axis := range percentAxes {
		if all.has(name) {
			geometry.set(name, resolvedPercent(all.get(name), sides[axis]))
		}
	}
	return geometry
}

// hasPercentLength says whether any length that may be written in percent is.
func hasPercentLength(all *attributes) bool {
	for name := range percentAxes {
		if strings.HasSuffix(strings.TrimSpace(all.get(name)), "%") {
			return true
		}
	}
	return false
}

// resolvedList is a list of lengths with those in percent written as numbers, shares of a side.
func resolvedList(lengths string, side float64) string {
	items := strings.FieldsFunc(lengths, isListSeparator)
	for index, item := range items {
		items[index] = resolvedPercent(item, side)
	}
	return strings.Join(items, " ")
}

// resolvedPercent is a length in percent written as a number, a share of a side. Any other
// length, or one that cannot be read, is kept as it was, for the reader to take or refuse.
func resolvedPercent(length string, side float64) string {
	share, isPercent := strings.CutSuffix(strings.TrimSpace(length), "%")
	number, found := decimal(share)
	if !isPercent || !found {
		return length
	}
	return strconv.FormatFloat(number/100*side, 'g', -1, 64)
}
