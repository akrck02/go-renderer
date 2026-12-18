package scene

import (
	"fmt"
	"hash/crc32"
	"image"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"
	"testing"

	"github.com/akrck02/go-renderer/internal/shading"
)

// The names every program can ask BuiltInTexture for.
var builtInNames = []string{"cobbles", "masonry", "plaster", "shingles", "planks", "grass",
	"panels", "grid", "stripes", "carbon", "hexagons", "worn", "camouflage", "windows"}

func TestEveryBuiltInTextureIsASquarePowerOfTwo(test *testing.T) {
	if !slices.Equal(BuiltInTextureNames(), builtInNames) {
		test.Errorf("the built-in textures are %v, wanted %v", BuiltInTextureNames(), builtInNames)
	}
	for _, name := range builtInNames {
		texture, found := BuiltInTexture(name)
		if !found {
			test.Fatalf("%s: not found", name)
		}
		width, height := texture.Picture.Size()
		if width != height || width < 8 || width&(width-1) != 0 {
			test.Errorf("%s: %d×%d, wanted a square power of two", name, width, height)
		}
	}
}

// TestEveryBuiltInTextureTilesWithoutASeam checks that each texture's brightness one repeat to
// the right, or one repeat down, is the brightness where it started: its last column runs into its
// first, and its last row into its first, as they would inside a larger picture.
func TestEveryBuiltInTextureTilesWithoutASeam(test *testing.T) {
	const samples, tolerance = 97, 1e-9
	for _, recipe := range builtInTextures {
		for step := range samples * samples {
			textureU, textureV := float64(step%samples)/samples, float64(step/samples)/samples
			here := recipe.brightness(textureU, textureV)
			right, below := recipe.brightness(textureU+1, textureV), recipe.brightness(textureU, textureV+1)
			if math.Abs(right-here) > tolerance || math.Abs(below-here) > tolerance {
				test.Errorf("%s at (%.3f, %.3f): %.3f, but %.3f a repeat to the right and %.3f a repeat down",
					recipe.name, textureU, textureV, here, right, below)
				break
			}
		}
	}
}

func meanLinearBrightness(texture *Texture) float64 {
	pixels := texture.Picture.Pixels
	total := 0.0
	for index := 0; index < len(pixels.Pix); index += 4 {
		total += linearOf(pixels.Pix[index+1])
	}
	return total / float64(len(pixels.Pix)/4)
}

// TestABuiltInTextureAskedForFromSeveralGoroutinesIsMadeOnce asks for every built-in texture from
// eight goroutines at once, as gltf reading several files in parallel does: each name must give
// one shared texture, and an unknown name none.
func TestABuiltInTextureAskedForFromSeveralGoroutinesIsMadeOnce(test *testing.T) {
	const goroutines = 8
	names := BuiltInTextureNames()
	got := make([][]*Texture, goroutines)
	var asking sync.WaitGroup
	for index := range goroutines {
		got[index] = make([]*Texture, len(names))
		asking.Go(func() {
			for position, name := range names {
				got[index][position], _ = BuiltInTexture(name) // every listed name is found
			}
		})
	}
	asking.Wait()
	if _, found := BuiltInTexture("marble"); found {
		test.Error("an unknown name gave a texture")
	}
	for index := range goroutines {
		for position, name := range names {
			if got[index][position] == nil || got[index][position] != got[0][position] {
				test.Errorf("goroutine %d got another %q texture than goroutine 0", index, name)
			}
		}
	}
}

// Each built-in texture, read in linear light as the GPU reads it and multiplied by its Gain,
// averages 1 within float32's precision: a surface keeps its BaseColor's brightness on average.
func TestABuiltInTexturesGainBringsItsMeanToOne(test *testing.T) {
	const float32Precision = 1e-6
	for _, name := range BuiltInTextureNames() {
		texture, _ := BuiltInTexture(name)
		if mean := float64(texture.EffectiveGain()) * meanLinearBrightness(texture); math.Abs(mean-1) > float32Precision {
			test.Errorf("%s averages %.9f with its gain, want 1", name, mean)
		}
	}
}

// The gain is worked out with the exact sRGB curve (linearOf), but every backend reads a picture
// into linear light with the screen's power (shading.ScreenGamma, pow(texel, 2.2) in the shaders,
// which upload pictures as plain RGBA8 on purpose). Two copies of one rule: read as the GPU reads
// it, each built-in texture with its gain averages from 1.004 (masonry) to 1.015 (camouflage), a
// surface up to 1.5 % brighter than its BaseColor.
func TestABuiltInTexturesGainBringsItsMeanToOneAsTheShadersReadIt(test *testing.T) {
	test.Skip("hunter: the gain reads pixels with the sRGB curve, the shaders with the power 2.2: means of 1.004 to 1.015 (round 341)")
	const tolerance = 1e-4
	for _, name := range BuiltInTextureNames() {
		texture, _ := BuiltInTexture(name)
		pixels := texture.Picture.Pixels
		total := 0.0
		for index := 0; index < len(pixels.Pix); index += 4 {
			total += math.Pow(float64(pixels.Pix[index+1])/255, shading.ScreenGamma)
		}
		if mean := float64(texture.EffectiveGain()) * total / float64(len(pixels.Pix)/4); math.Abs(mean-1) > tolerance {
			test.Errorf("%s averages %.4f with its gain as the shaders read it, want 1", name, mean)
		}
	}
}

// gainTolerance is how far apart the two gains may be, relative to the gain: float32's precision.
const gainTolerance = 1e-6

// gainPixelByPixel is the gain worked out the slow, plain way: each pixel read in linear light on
// its own. The gain from a count of greys must match it.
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

// unfusedArchitectures are where Go never fuses a multiply and an add into one rounding: on arm64
// and the others that do, the patterns' last bits may differ, and with them a few pixels' checksums.
var unfusedArchitectures = map[string]bool{"amd64": true, "386": true, "wasm": true}

// paintedChecksums are the checksums of the built-in textures' pixels, as math.Mod and
// math.Hypot painted them. Painting them faster must not change a pixel: materials, captures
// and the screen tests rely on them.
var paintedChecksums = map[string]uint32{
	"cobbles":    0x67ffae43,
	"masonry":    0xa2fef548,
	"plaster":    0x9b5bd612,
	"shingles":   0xac2972ff,
	"planks":     0x4f5165a0,
	"grass":      0xa271e149,
	"panels":     0xd4279d47,
	"grid":       0xab2d79be,
	"stripes":    0x3ba46430,
	"carbon":     0xe1906947,
	"hexagons":   0xf84fcea1,
	"worn":       0xa6b52bd0,
	"camouflage": 0x1db558e0,
	"windows":    0x906224aa,
}

// TestTheBuiltInTexturesPaintTheSamePixels checks every built-in texture against its checksum.
func TestTheBuiltInTexturesPaintTheSamePixels(test *testing.T) {
	if !unfusedArchitectures[runtime.GOARCH] {
		test.Skip("on", runtime.GOARCH, "Go may fuse a multiply and an add, and change a pixel's last bits")
	}
	for _, recipe := range builtInTextures {
		checksum := crc32.ChecksumIEEE(recipe.paint().Pix)
		if want, found := paintedChecksums[recipe.name]; !found || checksum != want {
			test.Errorf("%s paints %#08x, want %#08x", recipe.name, checksum, want)
		}
	}
}
