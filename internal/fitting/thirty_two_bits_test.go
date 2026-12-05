package fitting

import (
	"image"
	"testing"
)

// Hunter q, round 43: what wraps where int has 32 bits (GOARCH=386, Android on 32-bit ARM, TinyGo).

// A picture far wider than the device keeps its shape when shrunk: width × largest side is
// 2^31 for a 524,288-pixel strip on a 4,096 device, past a 32-bit int.
func TestAVeryWideStripShrinksToTheLargestSide(test *testing.T) {
	test.Skip("hunter: Shrink's width*largestSide wraps where int has 32 bits; a 524,288 × 1 strip on a 4,096 device becomes 1 × 1 (severity 1)")
	strip := image.NewNRGBA(image.Rect(0, 0, 1<<19, 1))
	shrunk := Shrink(strip, 4096)
	if shrunk.Rect.Dx() != 4096 || shrunk.Rect.Dy() != 1 {
		test.Errorf("the strip shrank to %d × %d, want 4096 × 1", shrunk.Rect.Dx(), shrunk.Rect.Dy())
	}
}
