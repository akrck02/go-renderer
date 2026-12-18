// Package circlemask draws anti-aliased circles as grey masks: a filled disc, a ring and a soft
// shadow, each a square image whose pixels say how much of the shape covers them. The overlay
// keeps them in its atlas and draws pills, borders and shadows from their quarters.
//
// The atlas calls them only when a shape of a new size is drawn, never when one is found: their
// closures' captured values, which TinyGo keeps on the heap, are made only then.
package circlemask

import (
	"image"
	"math"
)

// Disc draws a filled circle of a radius in pixels, on a square of side 2·radius.
func Disc(radius int) *image.Alpha {
	return circle(radius, func(distance float64) float64 { return clampToUnit(float64(radius) - distance + 0.5) })
}

// Ring draws the outline of a circle of a radius in pixels, width pixels thick inside the radius,
// on a square of side 2·radius. The width may be a fraction of a pixel: a thin line, drawn faint.
func Ring(radius int, width float64) *image.Alpha {
	return circle(radius, func(distance float64) float64 {
		outer := clampToUnit(float64(radius) - distance + 0.5)
		inner := clampToUnit(float64(radius) - width - distance + 0.5)
		return outer - inner
	})
}

// Shadow draws a soft disc, solid up to radius minus blur and fading out to radius plus blur, in
// pixels, on a square of side 2·(radius+blur) rounded to whole pixels.
func Shadow(radius, blur float64) *image.Alpha {
	inner, outer := radius-blur, radius+blur
	return circle(int(math.Round(outer)), func(distance float64) float64 { return 1 - smoothStep(inner, outer, distance) })
}

// circle paints a square of side 2·radius with coverage as a function of the distance of each
// pixel's centre to the centre of the square.
func circle(radius int, coverage func(distance float64) float64) *image.Alpha {
	side := 2 * radius
	mask := image.NewAlpha(image.Rect(0, 0, side, side))
	for row := 0; row < side; row++ {
		for column := 0; column < side; column++ {
			distance := math.Hypot(float64(column)+0.5-float64(radius), float64(row)+0.5-float64(radius))
			mask.Pix[row*mask.Stride+column] = uint8(math.Round(255 * clampToUnit(coverage(distance))))
		}
	}
	return mask
}

// clampToUnit keeps a value between 0 and 1.
func clampToUnit(value float64) float64 { return math.Max(0, math.Min(1, value)) }

// smoothStep goes smoothly from 0 at edgeLow to 1 at edgeHigh; with no room between them, it
// steps at edgeLow.
func smoothStep(edgeLow, edgeHigh, value float64) float64 {
	if edgeHigh <= edgeLow {
		if value < edgeLow {
			return 0
		}
		return 1
	}
	amount := clampToUnit((value - edgeLow) / (edgeHigh - edgeLow))
	return amount * amount * (3 - 2*amount)
}
