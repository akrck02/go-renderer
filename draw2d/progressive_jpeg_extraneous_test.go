package draw2d

import (
	"bytes"
	"image/jpeg"
	"testing"
)

// image/jpeg, as libjpeg, decodes a JPEG with stray bytes between its segments: bytes that are not
// a marker, an escaped 0xFF ("\xff\x00") or a restart marker, which has no length. A progressive
// JPEG with any of them before its frame keeps its coefficients as any other, so DecodingBytes
// must count them; a file that slips one in is charged a third of what it takes.
func TestAProgressiveJPEGWithStrayBytesBeforeItsFrameIsCountedWhole(test *testing.T) {
	test.Skip("hunter: jpegFrame stops at bytes image/jpeg skips (a non-marker byte, \"\\xff\\x00\", a restart marker), so a progressive JPEG with one before its frame is charged no coefficients (severity 2, pre-existing)")
	const frameStart = 2 + 2 + 2 + 1 + 64 // the frame follows the start of image and the quantization table
	whole := progressiveGreyJPEG(progressiveGreySide)
	want := progressiveCoefficientBytes(whole)
	strays := map[string][]byte{"a byte that is no marker": {0x00}, "an escaped 0xFF": {0xff, 0x00}, "a restart marker": {0xff, 0xd0}}
	for name, stray := range strays {
		content := append(append(append([]byte{}, whole[:frameStart]...), stray...), whole[frameStart:]...)
		if _, err := jpeg.Decode(bytes.NewReader(content)); err != nil {
			test.Fatalf("%s: image/jpeg refuses it: %v", name, err)
		}
		if got := progressiveCoefficientBytes(content); got != want {
			test.Errorf("%s before the frame: %d bytes of coefficients counted, want %d", name, got, want)
		}
	}
}
