package videoframe

import (
	"image"
	"testing"
)

// flatPicture is a 4×2 picture of one luma and one chroma, the chroma planes interleaved as many
// decoders give them.
func flatPicture(luma, blue, red byte) Planes {
	chroma := []byte{blue, red, blue, red, blue, red, blue, red}
	return Planes{
		Luma: []byte{luma, luma, luma, luma, luma, luma, luma, luma}, LumaRow: 4,
		Blue: chroma, Red: chroma[1:], BlueRow: 4, RedRow: 4, BluePixel: 2, RedPixel: 2,
		Crop: image.Rect(0, 0, 4, 2),
	}
}

func TestVideoColoursBecomeRGBA(test *testing.T) {
	for _, colour := range []struct {
		name            string
		luma, blue, red byte
		want            [3]byte
	}{
		{"black", 16, 128, 128, [3]byte{0, 0, 0}},
		{"white", 235, 128, 128, [3]byte{255, 255, 255}},
		{"red", 81, 90, 240, [3]byte{255, 0, 0}},
		{"blue", 41, 240, 110, [3]byte{0, 0, 255}},
	} {
		into := image.NewNRGBA(image.Rect(0, 0, 4, 2))
		flatPicture(colour.luma, colour.blue, colour.red).ToRGBA(into)
		got := into.NRGBAAt(3, 1)
		for channel, want := range colour.want {
			value := [3]byte{got.R, got.G, got.B}[channel]
			if difference := int(value) - int(want); difference < -3 || difference > 3 || got.A != 255 {
				test.Errorf("%s turned into %v; want about %v, opaque", colour.name, got, colour.want)
				break
			}
		}
	}
}

func TestOnlyTheCropShows(test *testing.T) {
	planes := flatPicture(235, 128, 128)
	planes.Luma[1] = 16 // a black pixel just inside the crop's start
	planes.Crop = image.Rect(1, 0, 3, 2)
	into := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	planes.ToRGBA(into)
	if first := into.NRGBAAt(0, 0); first.R > 3 {
		test.Fatalf("the picture's first pixel is %v; want the crop's first, black", first)
	}
}

// A playing film turns a picture into colours at every frame: into a picture made once, that
// allocates nothing.
func TestTurningAPictureIntoColoursAllocatesNothing(test *testing.T) {
	planes, into := flatPicture(81, 90, 240), image.NewNRGBA(image.Rect(0, 0, 4, 2))
	if allocations := testing.AllocsPerRun(100, func() { planes.ToRGBA(into) }); allocations != 0 {
		test.Errorf("a picture allocated %v times", allocations)
	}
}

// firstPixelAt is the first pixel of a flat picture's colour, read as a picture lines tall.
func firstPixelAt(lines int, luma, blue, red byte) [3]byte {
	planes := flatPicture(luma, blue, red)
	planes.Crop = image.Rect(0, 0, 4, lines) // only the first row is read, into one row
	into := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	planes.ToRGBA(into)
	pixel := into.NRGBAAt(0, 0)
	return [3]byte{pixel.R, pixel.G, pixel.B}
}

// A film 720 lines tall (720p) is high definition, its colours the BT.709 standard's: the bytes
// of BT.709's pure red read as about pure red from 720 lines up, and as another colour, BT.601's,
// a line shorter.
func TestAPicture720LinesTallTakesTheHighDefinitionColours(test *testing.T) {
	const luma, blue, red = 63, 102, 240 // pure red in BT.709, limited range
	for _, lines := range []int{720, 1080} {
		got := firstPixelAt(lines, luma, blue, red)
		if got[0] < 252 || got[1] > 3 || got[2] > 3 {
			test.Errorf("BT.709's red, %d lines tall, read as %v; want about pure red", lines, got)
		}
	}
	if got := firstPixelAt(719, luma, blue, red); got == firstPixelAt(720, luma, blue, red) {
		test.Errorf("719 lines tall read as the high-definition colours, %v", got)
	}
}
