package overlay

import (
	"slices"

	"github.com/akrck02/go-renderer/internal/shading"
)

// CornersPerQuad is how many corners a rectangle is drawn with: two triangles of three, since
// OpenGL ES 2 cannot draw one rectangle many times (instancing).
const CornersPerQuad = 6

// FloatsPerVertex is how many floats one corner of a quad or a light takes. A quad's: screen position 2, atlas
// position 2, colour 4, picture position 2, backdrop 1. A light's: screen position 2, corner 2
// (-1 or 1 on each axis), colour 4, picture position 2, inner radius 1.
const FloatsPerVertex = 11

// Where each value of a light's corner starts, in floats from the corner's first. Backends that
// read the corners (gles' attributes, the Nintendo 3DS) read them by these names, so a change of
// layout follows them or does not build.
const (
	LightCornerScreen  = 0  // screen position, 2 floats
	LightCornerDisc    = 2  // place on the disc, 2 floats, -1 to 1 across the whole square
	LightCornerColor   = 4  // colour, 4 floats
	LightCornerPicture = 8  // picture position, 2 floats
	LightCornerInner   = 10 // inner radius, 1 float
)

// triangleCorners are a rectangle's two triangles: for each corner, which edges it is on (0 left
// or top, 2 right or bottom), into a quad's left, top, right, bottom.
var triangleCorners = [CornersPerQuad][2]int{{0, 0}, {0, 2}, {2, 2}, {0, 0}, {2, 2}, {2, 0}}

// AppendQuadVertices appends the corners of every quad, CornersPerQuad of FloatsPerVertex each,
// in the layout the OpenGL shaders read. A quad that shows no picture has -1 as its picture
// position; a sharp picture is marked with shading.SharpPictureOffset.
func AppendQuadVertices(vertices []float32, quads []Quad) []float32 {
	for _, quad := range quads {
		picture := [4]float32{-1, -1, -1, -1}
		if quad.Pictured {
			picture = quad.Picture
		}
		if quad.Pictured && quad.Sharp {
			picture[0] += shading.SharpPictureOffset
			picture[2] += shading.SharpPictureOffset
		}
		backdrop := float32(0)
		if quad.Backdrop {
			backdrop = 1
		}
		for _, corner := range triangleCorners {
			x, y := corner[0], corner[1]
			vertices = append(vertices, quad.Screen[x], quad.Screen[y+1], quad.Atlas[x], quad.Atlas[y+1],
				quad.Color[0], quad.Color[1], quad.Color[2], quad.Color[3], picture[x], picture[y+1], backdrop)
		}
	}
	return vertices
}

// AppendLightVertices appends the corners of every light, CornersPerQuad of FloatsPerVertex each,
// in the layout the OpenGL light shaders read, each value where its LightCorner name says.
// A clipped light is drawn as the part of its square within its clip (an empty square when none
// is), its disc and picture cut with it, so each light still takes CornersPerQuad corners.
func AppendLightVertices(vertices []float32, lights []LightQuad) []float32 {
	vertices = slices.Grow(vertices, len(lights)*CornersPerQuad*FloatsPerVertex)
	for _, light := range lights {
		screen, disc, picture := light.Shown()
		for _, corner := range triangleCorners {
			x, y := corner[0], corner[1]
			start := len(vertices)
			vertices = vertices[:start+FloatsPerVertex]
			values := (*[FloatsPerVertex]float32)(vertices[start:]) // an offset past it does not build
			values[LightCornerScreen], values[LightCornerScreen+1] = screen[x], screen[y+1]
			values[LightCornerDisc], values[LightCornerDisc+1] = disc[x], disc[y+1]
			copy(values[LightCornerColor:LightCornerColor+4], light.Color[:])
			values[LightCornerPicture], values[LightCornerPicture+1] = picture[x], picture[y+1]
			values[LightCornerInner] = light.Inner
		}
	}
	return vertices
}

// wholeDisc is where a light's whole square lies in the coordinates its disc is drawn in: from
// -1 at its left and top edges to 1 at its right and bottom ones.
var wholeDisc = [4]float32{-1, -1, 1, 1}

// noPicture is the picture position of a light that shines through none.
var noPicture = [4]float32{-1, -1, -1, -1}

// Shown is what a backend draws of the light: the part of its square on screen (all of it, or
// what lies within its clip when Clipped; an empty square when none does), where that part lies
// on its disc (-1 to 1 across the whole square, so the disc keeps its shape) and the part of its
// picture it covers (-1 on every edge when not Pictured). AppendLightVertices lays it out for
// the OpenGL shaders; a backend with a layout of its own reads it here.
func (light LightQuad) Shown() (screen, disc, picture [4]float32) {
	screen, disc = light.clipped()
	if !light.Pictured {
		return screen, disc, noPicture
	}
	return screen, disc, partOf(light.Picture, disc)
}

// clipped is the part of a light's square drawn on screen, within its clip when it has one, and
// where that part lies in the disc's coordinates (wholeDisc for the whole square).
func (light LightQuad) clipped() (screen, disc [4]float32) {
	if !light.Clipped {
		return light.Screen, wholeDisc
	}
	whole := light.Screen
	screen = [4]float32{max(whole[0], light.Clip[0]), max(whole[1], light.Clip[1]),
		min(whole[2], light.Clip[2]), min(whole[3], light.Clip[3])}
	screen[2], screen[3] = max(screen[2], screen[0]), max(screen[3], screen[1]) // none left: empty
	for edge := range 4 {
		axis := edge % 2
		disc[edge] = wholeDisc[edge]
		if side := whole[axis+2] - whole[axis]; side > 0 { // a square of no size shows nothing anyway
			disc[edge] = -1 + 2*(screen[edge]-whole[axis])/side
		}
	}
	return screen, disc
}

// partOf is the part of a rectangle (left, top, right, bottom) that a part of the disc's
// coordinates covers, the whole rectangle spanning wholeDisc.
func partOf(rectangle, disc [4]float32) [4]float32 {
	var part [4]float32
	for edge := range 4 {
		axis := edge % 2
		part[edge] = rectangle[axis] + (disc[edge]+1)/2*(rectangle[axis+2]-rectangle[axis])
	}
	return part
}
