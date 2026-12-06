package draw2d

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// texturedPicture is a picture of a side with a pattern that compresses as a photo's texture
// does: smooth gradients with fine detail, every pixel opaque unless withAlpha.
func texturedPicture(side int, withAlpha bool) *image.NRGBA {
	picture := image.NewNRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			opacity := uint8(255)
			if withAlpha {
				opacity = uint8(128 + (x*y)%128)
			}
			picture.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y), uint8((x ^ y) * 7), opacity})
		}
	}
	return picture
}

// BenchmarkDecodingATexture decodes a 1024 × 1024 picture as a scene's texture is: a PNG with
// opacity, an opaque one (which Go decodes as RGBA, not NRGBA) and a JPEG (YCbCr).
func BenchmarkDecodingATexture(benchmark *testing.B) {
	const side = 1024
	encoded := map[string][]byte{}
	for _, withAlpha := range []bool{true, false} {
		var content bytes.Buffer
		if err := png.Encode(&content, texturedPicture(side, withAlpha)); err != nil {
			benchmark.Fatal(err)
		}
		name := "png-opaque"
		if withAlpha {
			name = "png-alpha"
		}
		encoded[name] = content.Bytes()
	}
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, texturedPicture(side, false), &jpeg.Options{Quality: 90}); err != nil {
		benchmark.Fatal(err)
	}
	encoded["jpeg"] = photo.Bytes()
	for _, name := range []string{"png-alpha", "png-opaque", "jpeg"} {
		benchmark.Run(name, func(benchmark *testing.B) {
			benchmark.ReportAllocs()
			for range benchmark.N {
				if _, err := DecodeImage(bytes.NewReader(encoded[name])); err != nil {
					benchmark.Fatal(err)
				}
			}
		})
	}
}
