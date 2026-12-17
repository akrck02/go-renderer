package svg

import "strings"

// aspect is how a view box is fitted into the area it is drawn in (preserveAspectRatio): scaled
// alike on both axes so that all of it shows (meet) or so that it covers the area (slice), and
// placed by a share of the room left over on each axis (0 at the start, 1 at the end); or
// stretched to the area on each axis alone (none).
type aspect struct {
	alignX, alignY float64
	slice, none    bool
}

// centredMeet is SVG's default, xMidYMid meet: all of the view box shows, centred.
var centredMeet = aspect{alignX: 0.5, alignY: 0.5}

// alignShares are where Min, Mid and Max place a view box in the room left over.
var alignShares = map[string]float64{"Min": 0, "Mid": 0.5, "Max": 1}

// aspectOf reads a preserveAspectRatio: none, or an alignment such as xMinYMax, then meet or
// slice. What it cannot read is the default, as SVG says.
func aspectOf(value string) aspect {
	words := strings.Fields(value)
	if len(words) == 0 || len(words) > 2 || len(words) == 2 && words[1] != "meet" && words[1] != "slice" {
		return centredMeet
	}
	align := words[0]
	if align == "none" {
		return aspect{none: true}
	}
	if len(align) != len("xMidYMid") || align[0] != 'x' || align[4] != 'Y' {
		return centredMeet
	}
	alignX, foundX := alignShares[align[1:4]]
	alignY, foundY := alignShares[align[5:]]
	if !foundX || !foundY {
		return centredMeet
	}
	return aspect{alignX: alignX, alignY: alignY, slice: len(words) == 2 && words[1] == "slice"}
}

// rootAspect is how the root's view box is fitted into a picture. Without a viewBox there is
// nothing to fit, and SVG reads no preserveAspectRatio.
func rootAspect(all *attributes) aspect {
	if all.get("viewBox") == "" {
		return centredMeet
	}
	return aspectOf(all.get("preserveAspectRatio"))
}

// fitted is the transform that fits a view box into an area of width by height, as aspect says.
func fitted(box rectangle, width, height float64, fit aspect) transform {
	scaleX, scaleY := width/box.width, height/box.height
	if !fit.none {
		scale := min(scaleX, scaleY)
		if fit.slice {
			scale = max(scaleX, scaleY)
		}
		scaleX, scaleY = scale, scale
	}
	left := (width-box.width*scaleX)*fit.alignX - box.x*scaleX
	top := (height-box.height*scaleY)*fit.alignY - box.y*scaleY
	return transform{scaleX, 0, 0, scaleY, left, top}
}
