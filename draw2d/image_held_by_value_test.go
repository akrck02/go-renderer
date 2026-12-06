package draw2d

import (
	"image"
	"testing"
)

// sprite is a program's own structure holding a picture by value after a field of its own, as
// Image's exported fields allow.
type sprite struct {
	shown   bool
	picture Image
}

// ID works wherever an Image is kept. sync/atomic's 64-bit operations need an address that is a
// multiple of 8 on 32-bit machines (386, and the 3DS's arm), which Go promises only for the first
// word of an allocated structure: an Image held by value after another field starts 4 bytes in.
// Seen only on a 32-bit build: GOARCH=386 go test ./draw2d.
func TestAnImageHeldByValueInsideAnotherStructureHasAnID(test *testing.T) {
	test.Skip("hunter: Image.ID's atomic operations on its uint64 id panic with an unaligned 64-bit atomic operation on 32-bit builds when the Image is held by value after another field (severity 1, regression fde3bda)")
	held := &sprite{shown: true, picture: Image{Pixels: image.NewNRGBA(image.Rect(0, 0, 2, 2))}}
	if held.picture.ID() == 0 {
		test.Error("an image held inside another structure has no ID")
	}
}
