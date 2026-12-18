package fitting

import (
	"image"
	"testing"
)

// The largest side the tests fit pictures to, in pixels.
const testLargestSide = 16

// testPicture is what a backend hands Fit of a draw2d.Image: its number, version and pixels.
type testPicture struct {
	number, version uint64
	pixels          *image.NRGBA
}

// testPictures counts the pictures made, so each has a number of its own.
var testPictures uint64

func newTestPicture(width, height int) *testPicture {
	testPictures++
	return &testPicture{number: testPictures, pixels: image.NewNRGBA(image.Rect(0, 0, width, height))}
}

// A picture that fits is uploaded as it is: no copy is made or kept.
func TestAPictureThatFitsIsGivenBackAsItIs(test *testing.T) {
	pictures := NewPictures(testLargestSide)
	picture := newTestPicture(testLargestSide, testLargestSide)
	pixels, shrunk := pictures.Fit(picture.number, picture.version, picture.pixels)
	if pixels != picture.pixels || shrunk || pictures.Kept() != 0 {
		test.Errorf("a picture of the largest side came back shrunk %v, %d copies kept", shrunk, pictures.Kept())
	}
}

// A picture too long on either side is shrunk to fit, keeping its shape, and said to be shrunk
// the first time only: a second upload of the same version reuses the copy.
func TestALongPictureIsShrunkOnceAVersion(test *testing.T) {
	for _, size := range [][2]int{{64, 8}, {8, 64}} {
		pictures := NewPictures(testLargestSide)
		picture := newTestPicture(size[0], size[1])
		first, firstShrunk := pictures.Fit(picture.number, picture.version, picture.pixels)
		again, againShrunk := pictures.Fit(picture.number, picture.version, picture.pixels)
		if width, height := first.Rect.Dx(), first.Rect.Dy(); max(width, height) != testLargestSide || width*size[1] != height*size[0] {
			test.Errorf("a %d × %d picture was shrunk to %d × %d", size[0], size[1], width, height)
		}
		if !firstShrunk || againShrunk || again != first || pictures.Shrinks() != 1 {
			test.Errorf("a %d × %d picture fitted twice: shrunk %v then %v, %d shrinks; want one copy, made once",
				size[0], size[1], firstShrunk, againShrunk, pictures.Shrinks())
		}
	}
}

// A picture that changed is shrunk again, its new copy in place of the old.
func TestAChangedPictureIsShrunkAgain(test *testing.T) {
	pictures := NewPictures(testLargestSide)
	picture := newTestPicture(64, 64)
	pictures.Fit(picture.number, picture.version, picture.pixels)
	picture.version++
	if _, shrunk := pictures.Fit(picture.number, picture.version, picture.pixels); !shrunk || pictures.Shrinks() != 2 || pictures.Kept() != 1 {
		test.Errorf("after a change: shrunk %v, %d shrinks, %d copies; want true, 2 and 1", shrunk, pictures.Shrinks(), pictures.Kept())
	}
}

// The copy of a picture the program let go of goes with it, and Clear lets go of every copy.
func TestForgottenPicturesKeepNoCopies(test *testing.T) {
	pictures := NewPictures(testLargestSide)
	first, second := newTestPicture(64, 64), newTestPicture(32, 32)
	pictures.Fit(first.number, first.version, first.pixels)
	pictures.Fit(second.number, second.version, second.pixels)
	pictures.Forget(first.number)
	if pictures.Kept() != 1 {
		test.Errorf("%d copies kept after one of two pictures was forgotten; want 1", pictures.Kept())
	}
	pictures.Clear()
	if pictures.Kept() != 0 {
		test.Errorf("%d copies kept after Clear; want none", pictures.Kept())
	}
}

// Fitting a picture that fits, or one already shrunk and unchanged, allocates nothing: a
// backend may ask on any upload.
func TestFittingAnUnchangedPictureAllocatesNothing(test *testing.T) {
	pictures := NewPictures(testLargestSide)
	small, large := newTestPicture(8, 8), newTestPicture(64, 64)
	pictures.Fit(large.number, large.version, large.pixels)
	allocations := testing.AllocsPerRun(100, func() {
		pictures.Fit(small.number, small.version, small.pixels)
		pictures.Fit(large.number, large.version, large.pixels)
	})
	if allocations != 0 {
		test.Errorf("fitting unchanged pictures allocated %v times; want none", allocations)
	}
}
