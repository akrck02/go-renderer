package scene

import (
	"fmt"
	"image"
	"math"
	"math/rand/v2"
	"testing"
)

// Hunter q, round 94: the gain worked out from a count of greys (d8f5797) against the gain worked
// out pixel by pixel, as before it.

// gainTolerance is how far apart the two gains may be, relative to the gain: float32's precision.
const gainTolerance = 1e-6

// gainPixelByPixel is the gain as it was worked out before d8f5797: each pixel read in linear
// light on its own.
func gainPixelByPixel(pixels *image.NRGBA) float32 {
	total := 0.0
	for index := 0; index < len(pixels.Pix); index += 4 {
		total += linearOf(pixels.Pix[index])
	}
	return float32(float64(len(pixels.Pix)/4) / total)
}

// greyPicture is a square picture of a side whose pixels have the greys grey gives, opaque.
func greyPicture(side int, grey func(index int) uint8) *image.NRGBA {
	picture := image.NewNRGBA(image.Rect(0, 0, side, side))
	for index := 0; index < len(picture.Pix); index += 4 {
		value := grey(index / 4)
		picture.Pix[index], picture.Pix[index+1], picture.Pix[index+2], picture.Pix[index+3] = value, value, value, 255
	}
	return picture
}

// expectSameGain fails when the two ways of working out a picture's gain are further apart than
// float32's precision.
func expectSameGain(test *testing.T, what string, picture *image.NRGBA) {
	test.Helper()
	counted, pixelByPixel := gainToAverageOne(picture), gainPixelByPixel(picture)
	if math.Abs(float64(counted)/float64(pixelByPixel)-1) > gainTolerance {
		test.Errorf("%s: the gain from counted greys is %v, pixel by pixel %v", what, counted, pixelByPixel)
	}
}

func TestTheGainFromCountedGreysIsTheGainPixelByPixelOnRandomPictures(test *testing.T) {
	const pictures, side = 50, 64
	random := rand.New(rand.NewPCG(1, 2))
	for round := range pictures {
		darkest, lightest := random.IntN(256), random.IntN(256)
		low, high := min(darkest, lightest), max(darkest, lightest)
		picture := greyPicture(side, func(int) uint8 { return uint8(low + random.IntN(high-low+1)) })
		if low == 0 && high == 0 {
			continue // all black has no gain to compare (it cannot average 1)
		}
		expectSameGain(test, fmt.Sprintf("random picture %d", round), picture)
	}
}

// Every pixel of one grey: the gain is that grey's inverse in linear light, whichever way it is
// worked out, from the darkest grey that is not black up to white.
func TestAPictureOfOneGreyGainsTheInverseOfThatGrey(test *testing.T) {
	const side = 16
	for grey := 1; grey < 256; grey++ {
		picture := greyPicture(side, func(int) uint8 { return uint8(grey) })
		expectSameGain(test, "one grey", picture)
		if mean := float64(gainToAverageOne(picture)) * linearOf(uint8(grey)); math.Abs(mean-1) > gainTolerance {
			test.Errorf("all grey %d averages %v with its gain, want 1", grey, mean)
		}
	}
}

// A picture that is black but for one pixel, or black in all but one pixel: the black pixels
// count, adding nothing, in both.
func TestBlackPixelsAmongOthersCountTheSameEitherWay(test *testing.T) {
	const side = 128
	last := side*side - 1
	expectSameGain(test, "one white pixel among black", greyPicture(side, func(index int) uint8 {
		if index == last {
			return 255
		}
		return 0
	}))
	expectSameGain(test, "one black pixel among white", greyPicture(side, func(index int) uint8 {
		if index == last {
			return 0
		}
		return 255
	}))
	expectSameGain(test, "every grey, black included", greyPicture(side, func(index int) uint8 { return uint8(index) }))
}
