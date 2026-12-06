package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// Hunter q, round 43: what wraps where int has 32 bits (GOARCH=386, Android on 32-bit ARM, and the
// 3DS, whose TinyGo int has 32 bits and which draws with this painter).

// A picture far longer than the pictures image allows is scaled to the longest side, keeping its
// shape: width × 2,048 is 2^31 for a 1,048,576-pixel strip.
func TestAVeryLongPictureKeepsItsShapeInThePicturesImage(test *testing.T) {
	width, height := keptSize(draw2d.NewBlankImage(1<<20, 1), maximumPictureSide)
	if width != maximumPictureSide || height != 1 {
		test.Errorf("kept at %d × %d, want %d × 1", width, height, maximumPictureSide)
	}
}
