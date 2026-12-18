package water

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
)

// SeaSettings say what a sea looks like. Each length and depth left at zero takes its default, as
// its comment says, and so do the colours; one that is negative, not a number or infinite takes it
// too (isUsableLength).
type SeaSettings struct {
	Level      float32         // height of the still surface (world units)
	Shallow    graphics.Vector // colour over shallow ground; zero = a light, clear teal
	Deep       graphics.Vector // colour of deep water, and its opacity; zero = a dark, translucent teal
	Size       float32         // width of the surface, which follows the camera (world units); 0 = 1000
	WaveLength float32         // length of the main wave (world units); 0 = Size / 2000
	FloorDepth float32         // depth of the opaque floor drawn under the surface; 0 = Size / 500
	ColorDepth float32         // depth at which the colour is about two thirds of the way from Shallow to Deep; 0 = FloorDepth / 8
	ShoreFade  float32         // depth over which the sea fades into the shore; 0 = ColorDepth / 20
	Tide       *Tide           // raises and lowers the surface over an area; nil = still
	// GridDivisions is how many cells each side of the surface has; 0 = 256. A slow device (the
	// 3DS) wants fewer.
	GridDivisions int
}

// The defaults of SeaSettings.
var (
	defaultShallowColor = graphics.Vector{0.3, 0.62, 0.6, 0.5}
	defaultDeepColor    = graphics.Vector{0.05, 0.22, 0.28, 0.85}
)

const (
	defaultSize          = 1000
	defaultGridDivisions = 256
	// floorDarkening is how much darker than deep water the floor under it is drawn.
	floorDarkening = 0.6
)

// isUsableLength tells whether a length or a depth can build a sea: above 0 and finite. A NaN
// fails the first comparison; an infinite one would make the surface's vertices infinity times 0.
func isUsableLength(value float32) bool { return value > 0 && value <= math.MaxFloat32 }

// waveLengthOf is the main wave's length: as given, or Size / 2000.
func waveLengthOf(settings SeaSettings) float32 {
	if !isUsableLength(settings.WaveLength) {
		return settings.Size / 2000
	}
	return settings.WaveLength
}

// depthsOf is how deep the floor lies under the surface, the depth at which the colour is two
// thirds of the way to the deep one, and the depth over which the sea fades into the shore: each
// as given, or else Size / 500, an eighth of the floor's depth and a twentieth of the colour's.
func depthsOf(settings SeaSettings) (floor, color, shore float32) {
	floor, color, shore = settings.FloorDepth, settings.ColorDepth, settings.ShoreFade
	if !isUsableLength(floor) {
		floor = settings.Size / 500
	}
	if !isUsableLength(color) {
		color = floor / 8
	}
	if !isUsableLength(shore) {
		shore = color / 20
	}
	return floor, color, shore
}
