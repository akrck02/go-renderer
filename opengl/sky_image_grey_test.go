package opengl

import (
	"image"
	"image/color"
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Hunter q, round 83: sky images turned linear by the power 2.2, as pictures on meshes are.

// greyImage is a small square image of one grey (a cube face must be square).
func greyImage(grey uint8) image.Image {
	picture := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			picture.SetNRGBA(x, y, color.NRGBA{grey, grey, grey, 255})
		}
	}
	return picture
}

// skyOfOneGrey is an empty scene whose day and night skies are both the given image, without a
// moon, looking up into it.
func skyOfOneGrey(skyImage *scene.SkyImage) (*scene.Scene, viewpoint.Lens) {
	world := scene.New()
	world.Environment.SunDirection = graphics.Vector{0, 1, 0, 0}
	sky := *scene.DefaultSky()
	sky.Moon = nil
	sky.DayImage, sky.NightImage = skyImage, skyImage
	world.Environment.Sky = &sky
	lens := viewpoint.Lens{Position: graphics.Vector{0, 0, 0, 1}, Target: graphics.Vector{0, 1, -1, 1},
		Up: graphics.Vector{0, 1, 0, 0}, FieldOfViewRadians: 0.6, Near: 0.1, Far: 100}
	return world, lens
}

// A sky image shows its greys as they are, the dark ones too: the sky's shader turns them linear
// by the same power 2.2 the frame's end undoes, as for a picture on a mesh. With the GPU's sRGB
// decoding, grey 10 came out as about 16.
func TestASkyImagesGreyShowsAsItIs(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	for _, grey := range []uint8{10, 64, 200} {
		panorama := &scene.SkyImage{Equirectangular: greyImage(grey)}
		cube := &scene.SkyImage{}
		for face := range cube.Faces {
			cube.Faces[face] = greyImage(grey)
		}
		for name, skyImage := range map[string]*scene.SkyImage{"panorama": panorama, "cube": cube} {
			world, lens := skyOfOneGrey(skyImage)
			renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
			var pixel [4]byte
			gl.ReadPixels(texturedWidth/2, texturedHeight/2, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&pixel[0]))
			if difference := int(pixel[0]) - int(grey); difference > 1 || difference < -1 {
				test.Errorf("grey %d in a sky %s shows as %d", grey, name, pixel[0])
			}
		}
	}
}
