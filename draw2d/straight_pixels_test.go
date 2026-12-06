package draw2d

import (
	"bytes"
	"image"
	"image/color/palette"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"testing"
)

// Hunter q, round 89: the bulk conversion to straight RGBA, byte for byte against image/draw.

// randomBytes fills bytes from a generator.
func randomBytes(random *rand.Rand, into []byte) {
	for index := range into {
		into[index] = byte(random.UintN(256))
	}
}

// encodedAndDecoded is a picture written as a PNG or a JPEG and read back, as a file gives it.
func encodedAndDecoded(test *testing.T, picture image.Image, asJPEG bool) image.Image {
	test.Helper()
	var file bytes.Buffer
	var err error
	if asJPEG {
		err = jpeg.Encode(&file, picture, &jpeg.Options{Quality: 90})
	} else {
		err = png.Encode(&file, picture)
	}
	if err != nil {
		test.Fatal(err)
	}
	decoded, _, err := image.Decode(&file)
	if err != nil {
		test.Fatal(err)
	}
	return decoded
}

// Every kind of picture a file decodes into, at odd sizes, becomes the bytes image/draw gives:
// YCbCr at every subsampling (JPEG's, grey JPEGs decode to Gray), premultiplied RGBA at every
// opacity, 16-bit PNGs, paletted ones and CMYK.
func TestStraightPixelsAreTheBytesImageDrawGivesForEveryKind(test *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	bounds := image.Rect(0, 0, 37, 23)
	pictures := map[string]image.Image{}
	addSubsampledPictures(pictures, random, bounds)
	pictures["premultiplied RGBA"] = premultipliedPicture(random, bounds)
	addDecodedPictures(test, pictures, random, bounds)
	for name, picture := range pictures {
		fast, drawn := straightPixels(picture), drawnStraight(picture)
		if fast.Rect != drawn.Rect || !bytes.Equal(fast.Pix[:len(drawn.Pix)], drawn.Pix) {
			if index, differs := firstDifferentByte(fast.Pix, drawn.Pix); differs {
				test.Errorf("%s (%T): byte %d is %d, image/draw gives %d", name, picture, index, fast.Pix[index], drawn.Pix[index])
			}
		}
	}
}

// addSubsampledPictures adds a random YCbCr picture at every subsampling a JPEG may have.
func addSubsampledPictures(pictures map[string]image.Image, random *rand.Rand, bounds image.Rectangle) {
	for _, ratio := range []image.YCbCrSubsampleRatio{image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422,
		image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio440, image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410} {
		ycbcr := image.NewYCbCr(bounds, ratio)
		randomBytes(random, ycbcr.Y)
		randomBytes(random, ycbcr.Cb)
		randomBytes(random, ycbcr.Cr)
		pictures["YCbCr "+ratio.String()] = ycbcr
	}
}

// premultipliedPicture is a random premultiplied RGBA picture: no channel above its opacity, at
// every opacity.
func premultipliedPicture(random *rand.Rand, bounds image.Rectangle) *image.RGBA {
	premultiplied := image.NewRGBA(bounds)
	for start := 0; start < len(premultiplied.Pix); start += 4 {
		opacity := byte(random.UintN(256))
		premultiplied.Pix[start+3] = opacity
		for channel := range 3 {
			premultiplied.Pix[start+channel] = byte(random.UintN(uint(opacity) + 1))
		}
	}
	return premultiplied
}

// addDecodedPictures adds random pictures as a file decodes them: 16-bit and paletted PNGs, grey
// and colour JPEGs, CMYK, and grey with alpha.
func addDecodedPictures(test *testing.T, pictures map[string]image.Image, random *rand.Rand, bounds image.Rectangle) {
	deep := image.NewNRGBA64(bounds)
	randomBytes(random, deep.Pix)
	pictures["16-bit PNG"] = encodedAndDecoded(test, deep, false)
	paletted := image.NewPaletted(bounds, palette.Plan9)
	randomBytes(random, paletted.Pix)
	pictures["paletted PNG"] = encodedAndDecoded(test, paletted, false)
	grey := image.NewGray(bounds)
	randomBytes(random, grey.Pix)
	pictures["grey JPEG"] = encodedAndDecoded(test, grey, true)
	colourful := image.NewNRGBA(bounds)
	randomBytes(random, colourful.Pix)
	for start := 3; start < len(colourful.Pix); start += 4 {
		colourful.Pix[start] = 0xff
	}
	pictures["colour JPEG"] = encodedAndDecoded(test, colourful, true)
	cmyk := image.NewCMYK(bounds)
	randomBytes(random, cmyk.Pix)
	pictures["CMYK"] = cmyk
	pictures["grey with alpha"] = &image.NRGBA{Pix: colourful.Pix, Stride: colourful.Stride, Rect: bounds}
}

// firstDifferentByte is the index of the first of want's bytes that got differs at, and whether
// there is one.
func firstDifferentByte(got, want []byte) (int, bool) {
	for index := range want {
		if got[index] != want[index] {
			return index, true
		}
	}
	return 0, false
}
