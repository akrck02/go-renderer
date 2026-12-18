package gles

import (
	"math"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/shading"
)

// linearToScreen turns a linear colour into the screen's gamma (shading.ScreenGamma), as the scene
// shader does.
func linearToScreen(color graphics.Vector) graphics.Vector {
	return graphics.Vector{gammaOf(color[0]), gammaOf(color[1]), gammaOf(color[2]), color[3]}
}

// gammaOf is shading.GammaOf as a float32 channel.
func gammaOf(channel float32) float32 { return float32(shading.GammaOf(channel)) }

// screenToLinear turns a colour in the screen's gamma (an interface's) into linear colour.
func screenToLinear(color draw2d.Color) draw2d.Color {
	return draw2d.Color{linearOf(color[0]), linearOf(color[1]), linearOf(color[2]), color[3]}
}

// linearOf is a channel in the screen's gamma in linear light; nothing below 0.
func linearOf(channel float32) float32 {
	if channel <= 0 {
		return 0
	}
	return float32(math.Pow(float64(channel), shading.ScreenGamma))
}
