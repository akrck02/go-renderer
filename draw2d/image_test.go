package draw2d

import (
	"bytes"
	"errors"
	"hash/maphash"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"testing"
)

func TestAnImageKeepsStraightColours(test *testing.T) {
	premultiplied := image.NewRGBA(image.Rect(10, 10, 12, 12))
	premultiplied.Set(10, 10, color.NRGBA{R: 200, G: 100, B: 50, A: 128})
	picture := NewImage(premultiplied)
	if width, height := picture.Size(); width != 2 || height != 2 {
		test.Fatalf("size %d×%d; want the picture's 2×2", width, height)
	}
	if got := picture.Pixels.NRGBAAt(0, 0); got.A != 128 || got.R < 198 || got.R > 202 {
		test.Fatalf("first pixel %v; want the straight colour back, at the origin", got)
	}
	if NewImage(premultiplied).ID() == picture.ID() {
		test.Fatal("two images have the same id")
	}
}

func TestAChangedImageChangesTheFingerprint(test *testing.T) {
	picture := NewBlankImage(4, 4)
	var list List
	list.Image(picture, Rectangle{X: 0, Y: 0, Width: 40, Height: 40}, 8, Color{1, 1, 1, 1})
	seed := maphash.MakeSeed()
	before := list.Fingerprint(seed)
	if list.Fingerprint(seed) != before {
		test.Fatal("the same list has two fingerprints")
	}
	picture.Changed()
	if list.Fingerprint(seed) == before {
		test.Fatal("a picture with new pixels left the fingerprint as it was, so the frame would not be drawn")
	}
}

func TestNothingToShowDrawsNoImage(test *testing.T) {
	var list List
	area := Rectangle{Width: 40, Height: 40}
	list.Image(nil, area, 0, Color{1, 1, 1, 1})
	list.Image(NewBlankImage(0, 0), area, 0, Color{1, 1, 1, 1})
	list.Image(NewBlankImage(4, 4), area, 0, Color{1, 1, 1, 0})
	if !list.IsEmpty() {
		test.Fatalf("%d commands for no picture, an empty one and an invisible one; want none", len(list.Commands))
	}
}

func TestAPictureIsDecodedFromItsBytes(test *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		test.Fatal(err)
	}
	picture, err := DecodeImage(&encoded)
	if err != nil {
		test.Fatal(err)
	}
	if width, height := picture.Size(); width != 3 || height != 2 {
		test.Fatalf("decoded %d×%d; want 3×2", width, height)
	}
	if _, err := DecodeImage(strings.NewReader("not a picture")); err == nil {
		test.Fatal("bytes that are no picture decoded")
	}
}

// Opaque PNGs and JPEGs, most of a scene's textures, are converted to straight RGBA in bulk, not
// pixel by pixel: each must come out the byte image/draw's colour model gives, opacity and all,
// and a part of a larger picture (rows apart) must too.
func TestEveryKindOfPictureBecomesTheStraightPixelsDrawWouldGive(test *testing.T) {
	bounds := image.Rect(0, 0, 7, 5)
	premultiplied := image.NewRGBA(bounds)
	for index := range premultiplied.Pix {
		premultiplied.Pix[index] = uint8(index * 37)
	}
	for start := 0; start < len(premultiplied.Pix); start += 4 { // a valid premultiplied colour is no more than its opacity
		for channel := start; channel < start+3; channel++ {
			premultiplied.Pix[channel] = min(premultiplied.Pix[channel], premultiplied.Pix[start+3])
		}
	}
	photo := image.NewYCbCr(bounds, image.YCbCrSubsampleRatio420)
	for index := range photo.Y {
		photo.Y[index] = uint8(index * 11)
	}
	for index := range photo.Cb {
		photo.Cb[index], photo.Cr[index] = uint8(index*53), uint8(200-index*7)
	}
	larger := image.NewRGBA(image.Rect(0, 0, 12, 9))
	copy(larger.Pix, premultiplied.Pix)
	for name, picture := range map[string]image.Image{
		"premultiplied": premultiplied, "photo": photo, "part of a larger one": larger.SubImage(bounds),
	} {
		want := image.NewNRGBA(bounds)
		draw.Draw(want, bounds, picture, bounds.Min, draw.Src)
		if got := NewImage(picture).Pixels; !bytes.Equal(got.Pix, want.Pix) || got.Rect != want.Rect {
			test.Errorf("%s: %v\nwant %v", name, got.Pix, want.Pix)
		}
	}
}

// A picture's size is read from its header alone, so a program can count its pixels before it
// decodes them.
func TestAPicturesSizeIsReadFromItsHeader(test *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 30, 20))); err != nil {
		test.Fatal(err)
	}
	if width, height, err := PictureSize(encoded.Bytes()); err != nil || width != 30 || height != 20 {
		test.Errorf("read %d × %d, %v; want 30 × 20", width, height, err)
	}
	if _, _, err := PictureSize([]byte("not a picture")); !errors.Is(err, ImageNotDecoded) {
		test.Errorf("%v, not %s", err, ImageNotDecoded.Name())
	}
}
