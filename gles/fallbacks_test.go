package gles

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/internal/shading"
	"github.com/akrck02/go-renderer/opengl/overlay"
)

// litPanelFrame is a frame with a glass panel, a lighting and a card after both.
func litPanelFrame() *draw2d.List {
	var list draw2d.List
	list.Rectangle(draw2d.Rectangle{Width: 800, Height: 600}, 0, draw2d.MustHex("#808080"), draw2d.Transparent, 0)
	panel := draw2d.Rectangle{X: 20, Y: 20, Width: 300, Height: 120}
	list.Backdrop(panel, 0, 24)
	list.Rectangle(panel, 0, draw2d.MustHex("#ffffff20"), draw2d.Transparent, 0)
	list.PointLight(200, 200, 20, 80, draw2d.MustHex("#ffeeaa"))
	list.Lighting(draw2d.Color{0.6, 0.6, 0.8, 0.7})
	list.Rectangle(draw2d.Rectangle{X: 400, Y: 300, Width: 100, Height: 50}, 0, draw2d.MustHex("#ffffff"), draw2d.Transparent, 0)
	return &list
}

// drawnCorners sums the corners of every draw.
func drawnCorners(draws []recordedDraw) int {
	total := 0
	for _, draw := range draws {
		total += draw.count
	}
	return total
}

func TestWhenTheEffectShadersFailTheFrameIsDrawnPlainAndTheyAreNotTriedAgain(test *testing.T) {
	fake := newRecorder()
	renderer, err := NewFlatRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	var warnings []string
	renderer.quads.painter.Warn = func(message string) { warnings = append(warnings, message) }
	fake.failCompile = true // the blur and the lights are made on the first frame that needs them
	renderer.Draw(litPanelFrame(), draw2d.MustHex("#202020"), 800, 600, 1)
	if fake.snapshots != 0 {
		test.Errorf("a blur that could not be made copied the frame %d times", fake.snapshots)
	}
	if corners := drawnCorners(fake.draws); corners != 4*overlay.CornersPerQuad {
		test.Errorf("the ground, glass, panel and card drew %d corners, wanted %d", corners, 4*overlay.CornersPerQuad)
	}
	if len(warnings) != 2 {
		test.Errorf("warnings %q, wanted one for the blur and one for the lights", warnings)
	}
	compiled := len(fake.sources)
	renderer.Draw(litPanelFrame(), draw2d.MustHex("#202020"), 800, 600, 1)
	if len(fake.sources) != compiled || len(warnings) != 2 {
		test.Errorf("the second frame compiled %d more shaders and warned %d more times", len(fake.sources)-compiled, len(warnings)-2)
	}
}

func TestABackdropThenALightingCutTheDrawingInTheirOrder(test *testing.T) {
	fake := newRecorder()
	renderer, err := NewFlatRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Draw(litPanelFrame(), draw2d.MustHex("#202020"), 800, 600, 1)
	halvings := shading.BackdropHalvings(24)
	// the ground; the blur; the glass and the panel; the light; the multiply; the card
	wanted := 1 + halvings + 2 + 1 + 1 + 1 + 1
	if len(fake.draws) != wanted || fake.snapshots != 1 {
		test.Fatalf("%d draws and %d copies, wanted %d and 1", len(fake.draws), fake.snapshots, wanted)
	}
	panel, light, card := fake.draws[1+halvings+2], fake.draws[1+halvings+3], fake.draws[len(fake.draws)-1]
	if panel.count != 2*overlay.CornersPerQuad || light.count != overlay.CornersPerQuad || card.count != overlay.CornersPerQuad {
		test.Fatalf("glass and panel %d, light %d and card %d corners, wanted %d, %d and %d",
			panel.count, light.count, card.count, 2*overlay.CornersPerQuad, overlay.CornersPerQuad, overlay.CornersPerQuad)
	}
}
