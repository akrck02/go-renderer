package opengl

import (
	"image/color"
	"math"
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 68: a picture's colours turned linear, against a material's.

// plainPicture is a small picture of one grey.
func plainPicture(grey uint8) *draw2d.Image {
	picture := draw2d.NewBlankImage(4, 4)
	for y := range 4 {
		for x := range 4 {
			picture.Pixels.SetNRGBA(x, y, color.NRGBA{grey, grey, grey, 255})
		}
	}
	return picture
}

// A picture's grey shows as a material of that grey turned linear does, as gles shows it: both
// turn the screen's colours linear by the power 2.2 that the frame's end undoes (gles's
// textureColor). The desktop uploads pictures as sRGB, whose curve is not the power 2.2 the
// shader writes back with, so a dark picture comes out about twice as light as the same colour
// given as a material, and lighter than gles draws it: grey 10 shows as 16, beside 8.
func TestAPicturesGreyShowsAsTheSameGreyGivenAsAColour(test *testing.T) {
	test.Skip("hunter: opengl decodes pictures with the sRGB curve but encodes with pow(1/2.2): grey 10 in a picture shows as 16 where the same grey as a colour (and on gles) shows as 8 (severity 2, pre-existing)")
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	pictured, plain := world.Nodes[0].Mesh.Material, world.Nodes[1].Mesh.Material
	pictured.Kind, plain.Kind = scene.UnlitKind, scene.UnlitKind
	pictured.BaseColor, plain.Texture = graphics.Vector{1, 1, 1, 1}, nil
	for _, grey := range []uint8{10, 64} {
		pictured.Texture = &scene.Texture{Picture: plainPicture(grey)}
		linear := float32(math.Pow(float64(grey)/255, 2.2))
		plain.BaseColor = graphics.Vector{linear, linear, linear, 1}
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
		var left, right [4]byte
		gl.ReadPixels(texturedWidth/4, texturedHeight/2, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&left[0]))
		gl.ReadPixels(3*texturedWidth/4, texturedHeight/2, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&right[0]))
		if difference := int(left[0]) - int(right[0]); difference > 1 || difference < -1 {
			test.Errorf("grey %d shows as %d in a picture and %d as a colour", grey, left[0], right[0])
		}
	}
}
