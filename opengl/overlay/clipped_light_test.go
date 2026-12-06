package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// draw2d promises that a command drawn inside a clip draws nothing outside it (Command.Clip). The
// painter cuts every quad to its command's clip, but the lights went to their own list, each with
// its whole square, and the Lighting lights its own clip or the whole frame: a lamp in a scrolled
// panel shone over the interface around the panel (hunter q, round 208). A light keeps its whole
// square, so its disc keeps its shape, and what is drawn of it lies inside its clip.
func TestALightAddedInsideAClipShinesOnlyInsideIt(test *testing.T) {
	var list draw2d.List
	panel := draw2d.Rectangle{X: 100, Y: 100, Width: 50, Height: 50}
	list.PushClip(panel)
	list.PointLight(125, 140, 10, 100, draw2d.Color{1, 1, 1, 1})
	list.PopClip()
	list.Lighting(draw2d.Color{1, 1, 1, 0.5})
	_, lights, lightings := paintWithLights(test, &list, 1)
	if len(lights) != 1 || len(lightings) != 1 {
		test.Fatalf("one light and one lighting became %d and %d", len(lights), len(lightings))
	}
	clip := [4]float32{panel.X, panel.Y, panel.Right(), panel.Bottom()}
	vertices := AppendLightVertices(nil, lights)
	for corner := 0; corner < len(vertices); corner += FloatsPerVertex {
		x, y := vertices[corner], vertices[corner+1]
		if !within([4]float32{x, y, x, y}, clip) {
			test.Errorf("the light is drawn at (%v, %v), past its clip %v", x, y, clip)
		}
	}
	// the light's centre, 125 across and 40 above the clip's bottom, stays at the disc's middle
	if left, right := vertices[LightCornerDisc], vertices[LightCornerDisc+2*FloatsPerVertex]; left != -0.25 || right != 0.25 {
		test.Errorf("the disc's coordinates across the clip are %v to %v, want -0.25 to 0.25: the disc is squeezed", left, right)
	}
}

// within tells whether a rectangle on screen (left, top, right, bottom) lies inside another.
func within(area, outer [4]float32) bool {
	return area[0] >= outer[0] && area[1] >= outer[1] && area[2] <= outer[2] && area[3] <= outer[3]
}

// A light that shines through a picture, cut by its clip, reads only the part of its picture that
// lies within the clip: the picture is cut with the square, not squeezed into what is left of it.
func TestAClippedPictureLightReadsTheMatchingPartOfItsPicture(test *testing.T) {
	light := LightQuad{Screen: [4]float32{0, 0, 100, 100}, Picture: [4]float32{200, 300, 240, 340}, Pictured: true,
		Clip: [4]float32{50, 0, 100, 25}, Clipped: true}
	vertices := AppendLightVertices(nil, []LightQuad{light})
	const picture = 8 // where a corner's picture position starts among its floats
	first, opposite := vertices[picture:picture+2], vertices[2*FloatsPerVertex+picture:2*FloatsPerVertex+picture+2]
	if first[0] != 220 || first[1] != 300 || opposite[0] != 240 || opposite[1] != 310 {
		test.Errorf("the clipped light reads its picture from %v to %v, want (220, 300) to (240, 310)", first, opposite)
	}
}
