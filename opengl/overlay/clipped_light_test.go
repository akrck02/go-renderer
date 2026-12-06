package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// draw2d promises that a command drawn inside a clip draws nothing outside it (Command.Clip). The
// painter cuts every quad to its command's clip, but the lights go to their own list, which keeps
// each light's whole square, and the Lighting lights its own clip or the whole frame: a lamp in a scrolled panel shines over the interface around the
// panel when the Lighting that takes it has no clip of its own.
func TestALightAddedInsideAClipShinesOnlyInsideIt(test *testing.T) {
	test.Skip("hunter: a light inside a clip keeps its whole square, past the clip draw2d promises (round 208)")
	var list draw2d.List
	panel := draw2d.Rectangle{X: 100, Y: 100, Width: 50, Height: 50}
	list.PushClip(panel)
	list.PointLight(125, 125, 10, 100, draw2d.Color{1, 1, 1, 1})
	list.PopClip()
	list.Lighting(draw2d.Color{1, 1, 1, 0.5})
	_, lights, lightings := paintWithLights(test, &list, 1)
	if len(lights) != 1 || len(lightings) != 1 {
		test.Fatalf("one light and one lighting became %d and %d", len(lights), len(lightings))
	}
	clip := [4]float32{panel.X, panel.Y, panel.Right(), panel.Bottom()}
	if shown, lit := lights[0].Screen, lightings[0].Area; !within(shown, clip) && !within(lit, clip) {
		test.Errorf("the light covers %v and its lighting %v, past the light's clip %v", shown, lit, clip)
	}
}

// within tells whether a rectangle on screen (left, top, right, bottom) lies inside another.
func within(area, outer [4]float32) bool {
	return area[0] >= outer[0] && area[1] >= outer[1] && area[2] <= outer[2] && area[3] <= outer[3]
}
