package draw2d

import (
	"bytes"
	"runtime"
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

// A progressive JPEG is decoded by keeping every block's coefficients, 4 bytes a pixel for each
// colour, until its last scan has been read: DecodingBytes must count them, or a file of
// progressive textures overruns the loader's memory allowance as a 16-bit PNG did.
func TestDecodingBytesCoverAProgressiveJPEG(test *testing.T) {
	test.Skip("hunter: DecodingBytes leaves out the coefficients a progressive JPEG keeps while decoding, about twice to four times its charge (severity 2, pre-existing)")
	content := progressiveGreyJPEG(progressiveGreySide)
	counted, err := DecodingBytes(content)
	if err != nil {
		test.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, err := DecodeImage(bytes.NewReader(content)); err != nil {
		test.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	allocated := int64(after.TotalAlloc-before.TotalAlloc) - int64(len(content)) // its copy, read whole
	if allocated > counted+decoderWorkingBytes {
		test.Errorf("decoding a progressive JPEG allocated %d bytes, %d were counted", allocated, counted)
	}
}
