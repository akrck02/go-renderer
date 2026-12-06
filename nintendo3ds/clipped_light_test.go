package nintendo3ds

import (
	"testing"

	"github.com/akrck02/go-renderer/opengl/overlay"
)

// draw2d promises that what is drawn inside a clip stays inside it, and the overlay's painter now
// gives every light added inside a clip its Clip (overlay.LightQuad.Clipped): opengl and gles draw
// only the part of the square within it (overlay.AppendLightVertices). The 3DS writes each light's
// whole square, a disc's or a picture's alike, so a lamp in a scrolled panel on the 3DS still
// shines over the interface around it.
func TestAClippedLightIsWrittenOnlyInsideItsClip(test *testing.T) {
	test.Skip("hunter: the 3DS writes a clipped light's whole square, past its clip (round 216)")
	clip := [4]float32{0, 0, 60, 25}
	lights := []overlay.LightQuad{
		{Screen: [4]float32{10, 10, 50, 50}, Color: [4]float32{1, 1, 1, 1}, Clip: clip, Clipped: true},
		{Screen: [4]float32{10, 10, 50, 50}, Color: [4]float32{1, 1, 1, 1}, Picture: [4]float32{0, 0, 32, 32}, Pictured: true,
			Clip: clip, Clipped: true},
	}
	lightings := []overlay.Lighting{{Area: [4]float32{0, 0, 400, 240}}}
	vertices := make([]float32, (len(lights)+1+len(lightings))*4*floatsPerQuadVertex)
	writeLightVertices(vertices, nil, lights, lightings, 64)
	for corner := range len(lights) * 4 {
		x, y := vertices[corner*floatsPerQuadVertex], vertices[corner*floatsPerQuadVertex+1]
		if x < clip[0] || y < clip[1] || x > clip[2] || y > clip[3] {
			test.Errorf("light %d has a corner at (%v, %v), past its clip %v", corner/4, x, y, clip)
		}
	}
}
