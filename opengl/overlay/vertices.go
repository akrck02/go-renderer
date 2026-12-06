package overlay

import "github.com/akrck02/go-renderer/internal/shading"

// CornersPerQuad is the corners a rectangle is drawn with: two triangles, as OpenGL ES 2 cannot
// draw instances.
const CornersPerQuad = 6

// FloatsPerVertex is one corner of a quad or a light. A quad's: screen position 2, atlas
// position 2, colour 4, picture position 2, backdrop 1. A light's: screen position 2, corner 2
// (-1 or 1 on each axis), colour 4, picture position 2, inner radius 1.
const FloatsPerVertex = 11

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
// in the layout the OpenGL light shaders read.
func AppendLightVertices(vertices []float32, lights []LightQuad) []float32 {
	for _, light := range lights {
		picture := [4]float32{-1, -1, -1, -1}
		if light.Pictured {
			picture = light.Picture
		}
		for _, corner := range triangleCorners {
			x, y := corner[0], corner[1]
			vertices = append(vertices, light.Screen[x], light.Screen[y+1], float32(x-1), float32(y-1),
				light.Color[0], light.Color[1], light.Color[2], light.Color[3], picture[x], picture[y+1], light.Inner)
		}
	}
	return vertices
}
