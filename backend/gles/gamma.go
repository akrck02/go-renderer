package gles

import (
	"math"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
)

// screenGamma is the gamma of a screen that does not encode sRGB itself: colours are worked out
// in linear light and turned into it at the end, as the scene shader does.
const screenGamma = 2.2

// linearToScreen turns a linear colour into the screen's gamma, as the scene shader does.
func linearToScreen(color graphics.Vector) graphics.Vector {
	return graphics.Vector{gammaOf(color[0]), gammaOf(color[1]), gammaOf(color[2]), color[3]}
}

// gammaOf is a linear channel in the screen's gamma; nothing below 0.
func gammaOf(channel float32) float32 {
	if channel <= 0 {
		return 0
	}
	return float32(math.Pow(float64(channel), 1/screenGamma))
}

// screenToLinear turns a colour in the screen's gamma (an interface's) into linear colour.
func screenToLinear(color draw2d.Color) draw2d.Color {
	return draw2d.Color{linearOf(color[0]), linearOf(color[1]), linearOf(color[2]), color[3]}
}

// linearOf is a channel in the screen's gamma in linear light; nothing below 0.
func linearOf(channel float32) float32 {
	if channel <= 0 {
		return 0
	}
	return float32(math.Pow(float64(channel), screenGamma))
}
