package draw2d

import (
	"bytes"
	"image"
	"image/jpeg"
	"testing"
)

// jpegHeader writes the start of a JPEG: a Huffman table segment (whose marker shares the frames'
// range), then a frame of a marker, a size and components with their sampling (0x22 is two blocks
// across and two down in each unit).
func jpegHeader(frameMarker byte, width, height int, samplings ...byte) []byte {
	var file bytes.Buffer
	file.Write([]byte{0xff, 0xd8})
	file.Write([]byte{0xff, 0xc4, 0x00, 0x03, 0x00}) // a Huffman table segment, cut short
	file.Write([]byte{0xff, frameMarker, 0x00, byte(8 + 3*len(samplings)), 0x08})
	file.Write([]byte{byte(height >> 8), byte(height), byte(width >> 8), byte(width), byte(len(samplings))})
	for index, sampling := range samplings {
		file.Write([]byte{byte(index + 1), sampling, 0x00})
	}
	return file.Bytes()
}

// A progressive colour JPEG keeps a block for each 8 × 8 samples of each component, over whole
// units of its largest sampling: 100 × 60 pixels at 4:2:0 are 7 × 4 units of 16 × 16 pixels, four
// luma blocks and one of each colour in every unit.
func TestAProgressiveJPEGsCoefficientsAreCountedPerComponent(test *testing.T) {
	const units, blocksPerUnit = 7 * 4, 4 + 1 + 1
	header := jpegHeader(jpegProgressiveFrame, 100, 60, 0x22, 0x11, 0x11)
	if counted := progressiveCoefficientBytes(header); counted != units*blocksPerUnit*coefficientBytesPerBlock {
		test.Fatalf("counted %d bytes of coefficients, want %d", counted, units*blocksPerUnit*coefficientBytesPerBlock)
	}
}

// A baseline JPEG is drawn as it is read and keeps no coefficients; content that is not a JPEG
// keeps none either.
func TestABaselineJPEGKeepsNoCoefficients(test *testing.T) {
	var baseline bytes.Buffer
	if err := jpeg.Encode(&baseline, image.NewGray(image.Rect(0, 0, 64, 64)), nil); err != nil {
		test.Fatal(err)
	}
	for name, content := range map[string][]byte{
		"Go's baseline JPEG": baseline.Bytes(),
		"a baseline header":  jpegHeader(jpegFirstFrame, 100, 60, 0x22, 0x11, 0x11),
		"not a JPEG":         []byte("\x89PNG\r\n\x1a\n"),
	} {
		if counted := progressiveCoefficientBytes(content); counted != 0 {
			test.Errorf("%s: %d bytes of coefficients counted", name, counted)
		}
	}
}

// Stray bytes that are no marker at all, not even an 0xFF, are passed over to the next marker.
func TestStrayBytesThatAreNoMarkerArePassedOver(test *testing.T) {
	header := jpegHeader(jpegProgressiveFrame, 100, 60, 0x22, 0x11, 0x11)
	const afterStart = 2
	strayed := append(append(append([]byte{}, header[:afterStart]...), 0x12, 0x34, 0x56), header[afterStart:]...)
	if got, want := progressiveCoefficientBytes(strayed), progressiveCoefficientBytes(header); got != want {
		test.Fatalf("with stray bytes %d bytes of coefficients counted, want %d", got, want)
	}
}
