package draw2d

import (
	"bytes"
	"image"
	"image/jpeg"
	"slices"
	"testing"
)

// progressiveGreySide is the side, in pixels, of the progressive JPEG decoded here: large enough
// that what decoding keeps for each pixel outweighs the decoders' own working memory.
const progressiveGreySide = 1024

// progressiveGreyJPEG writes a grey JPEG stored progressively (as a photo saved "for the web" is),
// a picture of one flat grey in a single scan of its blocks' average values. Go's encoder writes
// only baseline JPEGs, so its few markers are written here by hand.
func progressiveGreyJPEG(side int) []byte {
	var file bytes.Buffer
	file.Write([]byte{0xff, 0xd8})                   // start of image
	file.Write([]byte{0xff, 0xdb, 0x00, 0x43, 0x00}) // quantization table 0, 64 steps follow
	file.Write(bytes.Repeat([]byte{1}, 64))          // every step 1
	file.Write([]byte{0xff, 0xc2, 0x00, 0x0b, 0x08}) // progressive frame, 8 bits a sample
	file.Write([]byte{byte(side >> 8), byte(side), byte(side >> 8), byte(side)})
	file.Write([]byte{0x01, 0x01, 0x11, 0x00})                                     // one component, no subsampling, table 0
	file.Write([]byte{0xff, 0xc4, 0x00, 0x14, 0x00, 0x01})                         // Huffman table for averages: one code...
	file.Write(make([]byte, 15))                                                   // ...of one bit...
	file.Write([]byte{0x00})                                                       // ...for "no change"
	file.Write([]byte{0xff, 0xda, 0x00, 0x08, 0x01, 0x01, 0x00, 0x00, 0x00, 0x00}) // the averages' scan
	blocks := (side / 8) * (side / 8)
	file.Write(make([]byte, blocks/8)) // a zero bit for each block: no change from the one before
	file.Write([]byte{0xff, 0xd9})     // end of image
	return file.Bytes()
}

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

// image/jpeg, as libjpeg, decodes a JPEG with stray bytes between its segments: bytes that are not
// a marker, an escaped 0xFF ("\xff\x00") or a restart marker, which has no length. A progressive
// JPEG with any of them before its frame keeps its coefficients as any other, so they must be
// counted whole: a file that slips one in would be charged a third of what it takes.
func TestStrayBytesBeforeAProgressiveFrameAreLookedPast(test *testing.T) {
	const frameStart = 2 + 2 + 2 + 1 + 64 // the frame follows the start of image and the quantization table
	whole := progressiveGreyJPEG(progressiveGreySide)
	want := progressiveCoefficientBytes(whole)
	strays := map[string][]byte{"a byte that is no marker": {0x00}, "an escaped 0xFF": {0xff, 0x00},
		"a restart marker": {0xff, 0xd0}, "bytes without an 0xFF": {0x12, 0x34, 0x56}}
	for name, stray := range strays {
		content := slices.Concat(whole[:frameStart], stray, whole[frameStart:])
		if _, err := jpeg.Decode(bytes.NewReader(content)); err != nil {
			test.Fatalf("%s: image/jpeg refuses it: %v", name, err)
		}
		if got := progressiveCoefficientBytes(content); got != want {
			test.Errorf("%s before the frame: %d bytes of coefficients counted, want %d", name, got, want)
		}
	}
}

// FuzzAJPEGsFrameIsFoundInsideIt walks any bytes as a JPEG's segments: the frame header found lies
// inside the content, and the coefficients counted for it are never negative, so a loader adding
// them to its count is never handed back memory it never had.
func FuzzAJPEGsFrameIsFoundInsideIt(f *testing.F) {
	f.Add(progressiveGreyJPEG(16))
	f.Add(jpegHeader(jpegProgressiveFrame, 100, 60, 0x22, 0x11, 0x11))
	f.Add(jpegHeader(jpegFirstFrame, 100, 60, 0x11))
	f.Fuzz(func(test *testing.T, content []byte) {
		frame, progressive := jpegFrame(content)
		if frame != nil && !insideOf(frame, content) {
			test.Fatalf("the frame header found (%d bytes) is not inside the content", len(frame))
		}
		counted := progressiveCoefficientBytes(content)
		if counted < 0 || (!progressive && counted != 0) {
			test.Fatalf("counted %d bytes of coefficients (progressive: %v)", counted, progressive)
		}
	})
}

// insideOf tells whether part is a piece of whole, sharing its memory.
func insideOf(part, whole []byte) bool {
	if len(part) == 0 {
		return true
	}
	for index := range whole {
		if &whole[index] == &part[0] {
			return index+len(part) <= len(whole)
		}
	}
	return false
}
