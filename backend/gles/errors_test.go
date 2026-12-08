package gles

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// A picture larger than the device's largest texture is drawn shrunk, and the program is told so
// once, by the code gles.picture-shrunk: a smaller picture than it asked for is no surprise.
func TestAPictureTooLargeForTheDeviceIsReportedAsShrunkOnce(test *testing.T) {
	if PictureShrunk.Name() != "gles.picture-shrunk" {
		test.Fatalf("PictureShrunk is %s", PictureShrunk.Name())
	}
	_, renderer, reported := newFittedScene(test, smallDevice)
	_, _, lens := newTexturedScene(test)
	tooLarge := draw2d.NewBlankImage(2*smallDevice.LargestTextureSide, smallDevice.LargestTextureSide)
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{Texture: &scene.Texture{Picture: tooLarge}}, []float32{0, 0, 1, 0, 0, 1})}
	for range 2 {
		renderer.Draw(world, lens, 640, 480)
	}
	if !slices.Equal(*reported, []string{PictureShrunk.Error()}) {
		test.Errorf("two frames of a %d px wide picture on a %d px device reported %q, want %q once",
			tooLarge.Pixels.Rect.Dx(), smallDevice.LargestTextureSide, *reported, PictureShrunk.Error())
	}
}
