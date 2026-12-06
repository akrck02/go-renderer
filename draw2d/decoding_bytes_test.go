package draw2d

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"runtime"
	"testing"
)

// decoderWorkingBytes is what a decoder allocates besides the pixels (its zlib window, its rows'
// filters, its tables), in bytes: the allowance DecodingBytes leaves to that.
const decoderWorkingBytes = 512 << 10

// pictureSide is the side, in pixels, of the pictures decoded here: large enough that the pixels
// outweigh the decoders' own working memory.
const pictureSide = 512

// encodedPictures are pictures of each kind a scene's file holds, encoded.
func encodedPictures(test *testing.T) map[string][]byte {
	test.Helper()
	bounds := image.Rect(0, 0, pictureSide, pictureSide)
	encoded := map[string][]byte{}
	encode := func(name string, write func(*bytes.Buffer) error) {
		var buffer bytes.Buffer
		if err := write(&buffer); err != nil {
			test.Fatal(err)
		}
		encoded[name] = buffer.Bytes()
	}
	translucent := image.NewNRGBA(bounds)
	translucent.Pix[3] = 128 // one translucent pixel: PNG keeps it straight RGBA
	encode("8-bit PNG", func(buffer *bytes.Buffer) error { return png.Encode(buffer, translucent) })
	encode("16-bit PNG", func(buffer *bytes.Buffer) error { return png.Encode(buffer, image.NewRGBA64(bounds)) })
	encode("grey PNG", func(buffer *bytes.Buffer) error { return png.Encode(buffer, image.NewGray(bounds)) })
	encode("JPEG", func(buffer *bytes.Buffer) error { return jpeg.Encode(buffer, image.NewRGBA(bounds), nil) })
	paletted := image.NewPaletted(bounds, color.Palette{color.Black, color.White})
	encode("GIF", func(buffer *bytes.Buffer) error { return gif.Encode(buffer, paletted, nil) })
	return encoded
}

// DecodingBytes counts at least what decoding a picture into an Image allocates, whatever it is
// stored as, so a loader that counts it before decoding is not overrun: a 16-bit PNG, counted at
// 4 bytes a pixel, took three times that.
func TestDecodingBytesCoverWhatDecodingAllocates(test *testing.T) {
	for name, content := range encodedPictures(test) {
		counted, err := DecodingBytes(content)
		if err != nil {
			test.Fatalf("%s: %v", name, err)
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if _, err := DecodeImage(bytes.NewReader(content)); err != nil {
			test.Fatalf("%s: %v", name, err)
		}
		runtime.ReadMemStats(&after)
		allocated := int64(after.TotalAlloc-before.TotalAlloc) - int64(len(content)) // its copy, read whole
		if allocated > counted+decoderWorkingBytes {
			test.Errorf("%s: decoding allocated %d bytes, %d were counted", name, allocated, counted)
		}
	}
}
