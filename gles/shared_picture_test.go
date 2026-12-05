package gles

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// One picture drawn smooth on one mesh and sharp on another (a tile set used both ways) is one
// texture whose sampling is set again at every switch: a frame that only draws must not make its
// smaller copies again, nor set its sampling, as the store promises.
func TestAPictureDrawnSmoothAndSharpIsNotResampledEveryFrame(test *testing.T) {
	fake, renderer, lens := newTexturedScene(test)
	picture := draw2d.NewBlankImage(16, 16)
	world := scene.New()
	world.Nodes = []*scene.Node{
		triangle(&scene.Material{Texture: &scene.Texture{Picture: picture}}, []float32{0, 0, 1, 0, 0, 1}),
		triangle(&scene.Material{Texture: &scene.Texture{Picture: picture, Sharp: true}}, []float32{0, 0, 1, 0, 0, 1}),
	}
	renderer.Draw(world, lens, 640, 480)
	fake.forget()
	fake.mipmaps = 0
	for range 10 {
		renderer.Draw(world, lens, 640, 480)
	}
	if fake.mipmaps != 0 || fake.textureUploads != 0 {
		test.Fatalf("ten frames that only draw made %d sets of smaller copies and %d uploads; want none", fake.mipmaps, fake.textureUploads)
	}
}
