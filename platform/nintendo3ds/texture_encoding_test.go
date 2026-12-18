package nintendo3ds

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/platform/nintendo3ds/internal/etc1"
	"github.com/akrck02/go-renderer/scene"
)

// pictureOf is a picture of a size painted by a function of each pixel.
func pictureOf(width, height int, paint func(x, y int) color.NRGBA) *image.NRGBA {
	picture := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			picture.SetNRGBA(x, y, paint(x, y))
		}
	}
	return picture
}

var (
	red  = color.NRGBA{255, 0, 0, 255}
	blue = color.NRGBA{0, 0, 255, 255}
)

func TestETC1BlocksAreTiledFromTheBottomAndStoredLittleEndian(test *testing.T) {
	picture := pictureOf(8, 8, func(x, y int) color.NRGBA {
		if x < 4 && y >= 4 {
			return red // the bottom-left block: the first one the PICA200 reads
		}
		return blue
	})
	encoded := encodeTexture(nil, picture, scene.ETC1)
	if len(encoded) != 4*8 {
		test.Fatalf("an 8 × 8 picture is %d bytes in ETC1, wanted four blocks of 8", len(encoded))
	}
	redBlock, blueBlock := blockOf([3]uint8{red.R, red.G, red.B}), blockOf([3]uint8{blue.R, blue.G, blue.B})
	first, second := binary.LittleEndian.Uint64(encoded), binary.LittleEndian.Uint64(encoded[8:])
	if first != etc1.EncodeBlock(&redBlock) || second != etc1.EncodeBlock(&blueBlock) {
		test.Errorf("the first two blocks are %#x and %#x, wanted the red block's word and then the blue one's", first, second)
	}
}

// blockOf is a 4 × 4 block of one colour.
func blockOf(colour [3]uint8) [16][3]uint8 {
	var block [16][3]uint8
	for index := range block {
		block[index] = colour
	}
	return block
}

func TestRGB565AndRGBA8PixelsAreTiledAsThePICA200ReadsThem(test *testing.T) {
	picture := pictureOf(8, 8, func(x, y int) color.NRGBA {
		if x == 0 && y == 7 {
			return red // bottom-left: the first pixel
		}
		return color.NRGBA{0, 255, 0, 128}
	})
	if encoded := encodeTexture(nil, picture, scene.RGB565); len(encoded) != 128 || encoded[0] != 0x00 || encoded[1] != 0xf8 || encoded[2] != 0xe0 || encoded[3] != 0x07 {
		test.Errorf("RGB565 starts % x, wanted red (00 f8) then green (e0 07)", encoded[:4])
	}
	if encoded := encodeTexture(nil, picture, scene.RGBA8); len(encoded) != 256 || encoded[0] != 255 || encoded[3] != 255 || encoded[4] != 128 || encoded[6] != 255 {
		test.Errorf("RGBA8 starts % x, wanted alpha, blue, green, red", encoded[:8])
	}
}

func TestATexturesSidesArePowersOfTwoFromEightTo1024(test *testing.T) {
	// 12 is as near 8 as 16, and rounds up: a texture never loses detail to a tie
	cases := map[int]int{1: 8, 8: 8, 12: 16, 30: 32, 100: 128, 64: 64, 90: 64, 1024: 1024, 3000: 1024}
	for side, wanted := range cases {
		if got := textureSide(side); got != wanted {
			test.Errorf("a side of %d becomes %d, wanted %d", side, got, wanted)
		}
	}
	scaled := fittedPixels(pictureOf(100, 30, func(x, y int) color.NRGBA { return red }))
	if bounds := scaled.Bounds(); bounds.Dx() != 128 || bounds.Dy() != 32 || scaled.NRGBAAt(127, 31) != red {
		test.Errorf("a picture of 100 × 30 became %v, its corner %v", bounds, scaled.NRGBAAt(127, 31))
	}
	// one side that fits is not enough: the other is scaled, and the picture with it
	if bounds := fittedPixels(pictureOf(100, 32, func(x, y int) color.NRGBA { return red })).Bounds(); bounds.Dx() != 128 || bounds.Dy() != 32 {
		test.Errorf("a picture of 100 × 32 became %v, want 128 × 32", bounds)
	}
}

func TestATextureWithTransparencyCannotLoseIt(test *testing.T) {
	seeThrough := draw2d.NewImage(pictureOf(8, 8, func(x, y int) color.NRGBA { return color.NRGBA{255, 255, 255, 100} }))
	opaque := draw2d.NewImage(pictureOf(8, 8, func(x, y int) color.NRGBA { return red }))
	cases := []struct {
		texture scene.Texture
		wanted  error
	}{
		{scene.Texture{Picture: seeThrough, Format: scene.ETC1}, TextureLosesTransparency},
		{scene.Texture{Picture: seeThrough, Format: scene.RGB565}, TextureLosesTransparency},
		{scene.Texture{Picture: seeThrough}, nil},
		{scene.Texture{Picture: opaque, Format: scene.ETC1}, nil},
	}
	for _, sample := range cases {
		if err := CheckTexture(&sample.texture); !errors.Is(err, sample.wanted) {
			test.Errorf("format %v: %v, wanted %v", sample.texture.Format, err, sample.wanted)
		}
	}
	if format := formatToUse(&scene.Texture{Picture: seeThrough, Format: scene.ETC1}); format != scene.RGBA8 {
		test.Errorf("a transparent picture asked in ETC1 is kept in %v, wanted RGBA8", format)
	}
}

func TestTexturesAreTiledFromTheBottomInMortonOrder(test *testing.T) {
	const size = 16
	pixels := make([]byte, size*size)
	at := func(x, y int) *byte { return &pixels[y*size+x] }
	*at(0, size-1) = 1 // bottom-left: the first pixel
	*at(1, size-1) = 2 // its right: the second
	*at(0, size-2) = 3 // above it: the third
	*at(8, size-1) = 4 // the next tile along the bottom row
	*at(0, size-9) = 5 // the first tile of the second row of tiles
	*at(7, 7) = 6      // the top-left tile's bottom row, its last pixel
	tiled := tileForPICA(nil, pixels, size)
	checks := map[int]byte{0: 1, 1: 2, 2: 3, 64: 4, 2 * 64: 5, 2*64 + mortonInTile(7, 0): 6}
	for index, want := range checks {
		if tiled[index] != want {
			test.Errorf("tiled[%d] = %d, want %d", index, tiled[index], want)
		}
	}
}

func TestPicturesAreTiledAsAlphaBlueGreenRed(test *testing.T) {
	const size = 8
	pixels := make([]byte, size*size*4)
	bottomLeft := (size - 1) * size * 4
	copy(pixels[bottomLeft:], []byte{10, 20, 30, 40}) // red, green, blue, alpha
	tiled := tileRGBAForPICA(nil, pixels, size)
	if tiled[0] != 40 || tiled[1] != 30 || tiled[2] != 20 || tiled[3] != 10 {
		test.Fatalf("first pixel %v, want 40 30 20 10", tiled[0:4])
	}
}
