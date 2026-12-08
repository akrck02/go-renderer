package opengl

import (
	"flag"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"
)

// checkRed reads the red of the pixel at (at, at) in the back buffer, within a rounding's step.
func checkRed(test *testing.T, name string, at int, wanted uint8) {
	test.Helper()
	checkRedAt(test, name, at, at, wanted)
}

// glFinishAndRead waits for the GPU and reads the pixel at (x, y), counted from the bottom-left.
func glFinishAndRead(x, y int, pixel *[4]uint8) {
	gl.Finish()
	gl.ReadPixels(int32(x), int32(y), 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&pixel[0]))
}

// checkRedAt reads the red of the pixel at (x, y), counted from the bottom-left as OpenGL does.
func checkRedAt(test *testing.T, name string, x, y int, wanted uint8) {
	test.Helper()
	const rounding = 2
	var pixel [4]uint8
	glFinishAndRead(x, y, &pixel)
	if difference := int(pixel[0]) - int(wanted); difference > rounding || difference < -rounding {
		test.Errorf("%s: red is %d, wanted %d", name, pixel[0], wanted)
	}
}

// The tolerances of a channel, in units of 255: blending rounds by a unit or two, and the blur
// adds a few more steps of rounding.
const (
	blendingTolerance = 2
	blurTolerance     = 4
)

// pixelFromTop reads the pixel at (x, y) of a frame height pixels tall, counted from the top-left
// as the overlay's layout counts.
func pixelFromTop(x, y, height int) [4]uint8 {
	var pixel [4]uint8
	glFinishAndRead(x, height-1-y, &pixel)
	return pixel
}

// checkPixel checks the red, green and blue of the pixel at (x, y) from the top-left, each within
// tolerance of what is wanted.
func checkPixel(test *testing.T, name string, x, y, height int, wanted [3]uint8, tolerance int) {
	test.Helper()
	pixel := pixelFromTop(x, y, height)
	for channel := range wanted {
		if difference := int(pixel[channel]) - int(wanted[channel]); difference > tolerance || difference < -tolerance {
			test.Errorf("%s at (%d, %d): %v, wanted %v", name, x, y, pixel[:3], wanted)
			return
		}
	}
}

// middlePixel is the pixel at the middle of a lightTestSide square frame.
func middlePixel() [4]byte {
	var pixel [4]byte
	gl.ReadPixels(lightTestSide/2, lightTestSide/2, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&pixel[0]))
	return pixel
}

// floorPixel reads the pixel at (x, y), counted from the bottom-left as OpenGL does.
func floorPixel(x, y int) [4]byte {
	var pixel [4]byte
	gl.ReadPixels(int32(x), int32(y), 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&pixel[0]))
	return pixel
}

// redAt reads the red of a pixel of the back buffer, counted from the bottom-left.
func redAt(x, y int) uint8 {
	var pixel [4]uint8
	glFinishAndRead(x, y, &pixel)
	return pixel[0]
}

// centrePixel is the pixel at the middle of the left quad of twoTintedQuads' frame.
func centrePixel() [4]byte {
	var pixel [4]byte
	gl.ReadPixels(texturedWidth/4, texturedHeight/2, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&pixel[0]))
	return pixel
}

// updateReferences writes the frames the tests draw as their new reference pictures:
// go test ./opengl -run Texture -update. Look at the pictures before committing them.
var updateReferences = flag.Bool("update", false, "write the drawn frames as the reference pictures in testdata")

// The tolerance of a comparison: a pixel differs when one of its channels is further than
// channelTolerance from the reference's, and a frame matches while at most differingShare of its
// pixels differ (drivers round a little differently).
const (
	channelTolerance = 8
	differingShare   = 0.005
)

// checkReferencePicture reads back the frame just drawn (width × height, the whole back buffer)
// and compares it with testdata/name.png within the tolerance, or writes it there with -update.
func checkReferencePicture(test *testing.T, name string, width, height int) {
	test.Helper()
	drawn := flipRows(readPixels(width, height), width, height)
	path := filepath.Join("testdata", name+".png")
	if *updateReferences {
		writePicture(test, path, drawn)
		return
	}
	reference := readPicture(test, path)
	if reference.Bounds() != drawn.Bounds() {
		test.Fatalf("%s: drawn %v, the reference is %v", name, drawn.Bounds(), reference.Bounds())
	}
	differing := countDifferingPixels(drawn, reference)
	if share := float64(differing) / float64(width*height); share > differingShare {
		failed := filepath.Join(test.TempDir(), name+".png")
		writePicture(test, failed, drawn)
		test.Errorf("%s: %d pixels (%.1f %%) differ from the reference; the frame drawn is in %s", name, differing, 100*share, failed)
	}
}

// countDifferingPixels counts the pixels with a channel further than the tolerance from the other
// picture's.
func countDifferingPixels(drawn *image.NRGBA, reference image.Image) int {
	differing := 0
	bounds := drawn.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			red, green, blue, _ := reference.At(x, y).RGBA()
			pixel := drawn.NRGBAAt(x, y)
			wanted := [3]uint32{red >> 8, green >> 8, blue >> 8}
			got := [3]uint32{uint32(pixel.R), uint32(pixel.G), uint32(pixel.B)}
			for channel := range wanted {
				if max(wanted[channel], got[channel])-min(wanted[channel], got[channel]) > channelTolerance {
					differing++
					break
				}
			}
		}
	}
	return differing
}

// readPicture reads a reference picture, failing the test when it is missing.
func readPicture(test *testing.T, path string) image.Image {
	test.Helper()
	file, err := os.Open(path)
	if err != nil {
		test.Fatalf("no reference picture (go test -update writes it): %v", err)
	}
	defer file.Close() // only read
	picture, err := png.Decode(file)
	if err != nil {
		test.Fatal(err)
	}
	return picture
}

// writePicture writes a picture as a PNG file.
func writePicture(test *testing.T, path string, picture image.Image) {
	test.Helper()
	file, err := os.Create(path)
	if err != nil {
		test.Fatal(err)
	}
	if err := png.Encode(file, picture); err != nil {
		test.Fatal(err)
	}
	if err := file.Close(); err != nil {
		test.Fatal(err)
	}
}
