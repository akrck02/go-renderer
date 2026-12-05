package overlay

import (
	"encoding/binary"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// Hunter q, round 43: what wraps where int has 32 bits (GOARCH=386, Android on 32-bit ARM, and the
// 3DS, whose TinyGo int has 32 bits and which draws with this painter).

// A picture far longer than the pictures image allows is scaled to the longest side, keeping its
// shape: width × 2,048 is 2^31 for a 1,048,576-pixel strip.
func TestAVeryLongPictureKeepsItsShapeInThePicturesImage(test *testing.T) {
	test.Skip("hunter: keptSize's width*longestSide wraps where int has 32 bits; a 1,048,576 × 1 strip is kept 1 × 1 (severity 1)")
	width, height := keptSize(draw2d.NewBlankImage(1<<20, 1), maximumPictureSide)
	if width != maximumPictureSide || height != 1 {
		test.Errorf("kept at %d × %d, want %d × 1", width, height, maximumPictureSide)
	}
}

// A colour glyph's PNG length near 2^31 is refused, not sliced: 4 + length wraps negative where
// int has 32 bits and passes the check against the record's length.
func TestAColourGlyphWithAHugeLengthIsRefused(test *testing.T) {
	test.Skip("hunter: readPicture's 4+length wraps where int has 32 bits; a length of 0x7FFFFFFF panics slicing (severity 1)")
	record := make([]byte, 5+4+8)
	record[0], record[1], record[4] = 8, 8, 8 // small metrics: an 8 × 8 picture
	binary.BigEndian.PutUint32(record[5:], 0x7FFFFFFF)
	font := &colourFont{bitmapData: record, strike: bitmapStrike{pixelsPerEm: 8}}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("reading the glyph panicked: %v", recovered)
		}
	}()
	if _, found := font.readPicture(0, 17, nil); found {
		test.Error("a glyph whose PNG runs past the table was read")
	}
}
