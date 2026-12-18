//go:build nintendo3ds

// Eight 2D lights on the Nintendo 3DS: five coloured panels on the top screen in a dim blue
// light, lit by a warm lamp, a cold one, a glow shining through a checked picture and a row of
// five small lamps, with a label drawn after the lighting, unlit. The bottom screen shows the
// same panels unlit, to compare, but for its left half, darkened inside a clip.
//
//	tinygo build -target=nintendo3ds -o lights3ds.3dsx ./cmd/lights3ds
package main

import (
	"image"
	"image/color"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/platform/nintendo3ds"
)

// checkSide is the checked picture's side, in pixels, and checkCell a check's.
const (
	checkSide = 16
	checkCell = 4
)

func main() {
	screen, err := nintendo3ds.OpenScreen()
	if err != nil {
		println(err.Error())
		return
	}
	bottom, err := nintendo3ds.OpenSecondScreen()
	if err != nil {
		println(err.Error())
		return
	}
	renderer, err := nintendo3ds.NewFlatRenderer(bottom, overlay.Fonts{})
	if err != nil {
		println(err.Error())
		return
	}
	lit, unlit := &draw2d.List{}, &draw2d.List{}
	addPanels(lit)
	addPanels(unlit)
	unlit.PushClip(draw2d.Rectangle{Width: nintendo3ds.SecondScreenWidth / 2, Height: nintendo3ds.SecondScreenHeight})
	unlit.Lighting(draw2d.Color{1, 1, 1, 0.5})
	unlit.PopClip()
	addLights(lit)
	lit.Rectangle(draw2d.Rectangle{X: 8, Y: 200, Width: 120, Height: 32}, 6, draw2d.MustHex("#ffffff"), draw2d.Transparent, 0)
	lit.Text("Unlit, after", 16, 221, 12, draw2d.Medium, draw2d.MustHex("#202020"))
	grey := draw2d.MustHex("#808080")
	for nintendo3ds.Running() {
		nintendo3ds.BeginFrame()
		renderer.PaintOn(screen, lit, grey)
		renderer.Paint(unlit, grey)
		nintendo3ds.EndFrame()
	}
}

// The panels' row, in pixels: five panels of panelSide, panelSpacing apart from firstPanelX,
// end at 292, inside the bottom screen's 320 as well as the top's 400.
const (
	firstPanelX  = 20
	panelSpacing = 56
	panelSide    = 48
	panelsY      = 100
)

// addPanels adds five panels of different colours in a row.
func addPanels(list *draw2d.List) {
	colours := []string{"#e85d5d", "#5de87a", "#5d8de8", "#e8d35d", "#ffffff"}
	for index, colour := range colours {
		area := draw2d.Rectangle{X: firstPanelX + float32(index)*panelSpacing, Y: panelsY, Width: panelSide, Height: panelSide}
		list.Rectangle(area, 8, draw2d.MustHex(colour), draw2d.Transparent, 0)
	}
}

// addLights adds the eight lights and lights the panels with them, in a dim blue.
func addLights(list *draw2d.List) {
	list.PointLight(90, 70, 15, 90, draw2d.MustHex("#ffd27a"))
	list.PointLight(320, 180, 10, 70, draw2d.Color{0.5, 0.7, 1, 1.5})
	list.SpriteLight(checks(), draw2d.Rectangle{X: 300, Y: 20, Width: 64, Height: 64}, draw2d.Color{1, 0.4, 0.8, 1})
	for index := range 5 {
		list.PointLight(40+float32(index)*80, 200, 10, 60, draw2d.Color{1, 1, 1, 0.6})
	}
	list.Lighting(draw2d.Color{0.35, 0.35, 0.5, 1})
}

// checks is a picture of white checks on clear ones, for a light to shine through.
func checks() *draw2d.Image {
	pixels := image.NewNRGBA(image.Rect(0, 0, checkSide, checkSide))
	for x := range checkSide {
		for y := range checkSide {
			if (x/checkCell+y/checkCell)%2 == 0 {
				pixels.Set(x, y, color.NRGBA{255, 255, 255, 255})
			}
		}
	}
	return draw2d.NewImage(pixels)
}
