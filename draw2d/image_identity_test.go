package draw2d

import (
	"image"
	"testing"
)

// ID tells images apart for the life of the program: the backends and the overlay keep a
// picture's texture by it, so two images sharing one would draw the first one's pixels for both.
// Image's fields are exported, so a program may make one without NewImage, as a literal holding
// its pixels; it is still an image of its own.
func TestImagesMadeWithoutNewImageAreToldApart(test *testing.T) {
	test.Skip("hunter: an Image made as a literal (&Image{Pixels: ...}, which its exported fields allow) has the ID 0, so two of them share the texture every backend keeps by ID and draw one another's pixels (severity 1, pre-existing)")
	first := &Image{Pixels: image.NewNRGBA(image.Rect(0, 0, 2, 2))}
	second := &Image{Pixels: image.NewNRGBA(image.Rect(0, 0, 4, 4))}
	if first.ID() == second.ID() {
		test.Errorf("two images made as literals share the ID %d", first.ID())
	}
	if made := NewImage(image.NewNRGBA(image.Rect(0, 0, 1, 1))); made.ID() == first.ID() || made.ID() == second.ID() {
		test.Errorf("an image made with NewImage shares the ID %d of one made as a literal", made.ID())
	}
}
