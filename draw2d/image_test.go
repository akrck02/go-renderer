package draw2d

import (
	"bytes"
	"hash/maphash"
	"image"
	"image/color"
	"image/color/palette"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"slices"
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
	if NewImage(premultiplied).Number() == picture.Number() {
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

// Opaque PNGs and JPEGs, most of a scene's textures, are converted to straight RGBA in bulk, not
// pixel by pixel. Every kind of picture a file decodes into, at odd sizes, becomes the bytes
// image/draw gives: YCbCr at every subsampling (JPEG's, grey JPEGs decode to Gray), premultiplied
// RGBA at every opacity, 16-bit PNGs, paletted ones, CMYK, and a part of a larger picture (rows
// apart).
func TestAnImagesPixelsAreTheStraightBytesImageDrawGivesForEveryKind(test *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	bounds := image.Rect(0, 0, 37, 23)
	pictures := map[string]image.Image{}
	addSubsampledPictures(pictures, random, bounds)
	premultiplied := premultipliedPicture(random, bounds)
	pictures["premultiplied RGBA"] = premultiplied
	larger := image.NewRGBA(image.Rect(0, 0, 50, 30))
	copy(larger.Pix, premultiplied.Pix)
	pictures["part of a larger picture"] = larger.SubImage(bounds)
	addDecodedPictures(test, pictures, random, bounds)
	for name, picture := range pictures {
		got, drawn := NewImage(picture).Pixels, drawnStraight(picture)
		if got.Rect != drawn.Rect {
			test.Errorf("%s (%T): the pixels span %v, image/draw's %v", name, picture, got.Rect, drawn.Rect)
			continue
		}
		if index, differs := firstDifferentByte(got.Pix, drawn.Pix); differs {
			test.Errorf("%s (%T): byte %d is %d, image/draw gives %d", name, picture, index, got.Pix[index], drawn.Pix[index])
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

// NewImage makes straight pixels of a premultiplied picture in pixels of its own: the program may
// still draw the picture it gave, so its half-transparent pixels must keep their premultiplied
// colours. Only a picture DecodeImage itself decoded is converted where it lies.
func TestAnImageMadeFromAPictureLeavesThePictureAsItWas(test *testing.T) {
	picture := image.NewRGBA(image.Rect(0, 0, 2, 1))
	copy(picture.Pix, []uint8{100, 50, 0, 128, 200, 100, 50, 255})
	given := slices.Clone(picture.Pix)
	made := NewImage(picture)
	if !slices.Equal(picture.Pix, given) {
		test.Errorf("the picture given became %v, was %v", picture.Pix, given)
	}
	if made.Pixels.Pix[0] == given[0] {
		test.Error("the half-transparent pixel was not made straight")
	}
}

// sprite is a program's own structure holding a picture by value after a field of its own, as
// Image's exported fields allow.
type sprite struct {
	shown   bool
	picture Image
}

// Number works wherever an Image is kept. sync/atomic's 64-bit operations need an address that is a
// multiple of 8 on 32-bit machines (386, and the 3DS's arm), which Go promises only for the first
// word of an allocated structure: an Image held by value after another field starts 4 bytes in.
// Seen only on a 32-bit build: GOARCH=386 go test ./draw2d.
func TestAnImageHeldByValueInsideAnotherStructureHasANumber(test *testing.T) {
	held := &sprite{shown: true, picture: Image{Pixels: image.NewNRGBA(image.Rect(0, 0, 2, 2))}}
	if held.picture.Number() == 0 {
		test.Error("an image held inside another structure has no number")
	}
}

// Number tells images apart for the life of the program: the backends and the overlay keep a
// picture's texture by it, so two images sharing one would draw the first one's pixels for both.
// Image's fields are exported, so a program may make one without NewImage, as a literal holding
// its pixels; it is still an image of its own.
func TestImagesMadeWithoutNewImageAreToldApart(test *testing.T) {
	first := &Image{Pixels: image.NewNRGBA(image.Rect(0, 0, 2, 2))}
	second := &Image{Pixels: image.NewNRGBA(image.Rect(0, 0, 4, 4))}
	if first.Number() == second.Number() {
		test.Errorf("two images made as literals share the number %d", first.Number())
	}
	if made := NewImage(image.NewNRGBA(image.Rect(0, 0, 1, 1))); made.Number() == first.Number() || made.Number() == second.Number() {
		test.Errorf("an image made with NewImage shares the number %d of one made as a literal", made.Number())
	}
}
