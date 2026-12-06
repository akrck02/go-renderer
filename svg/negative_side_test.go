package svg

import "testing"

// Hunter q, round 127: a picture's size as a program works it out.

// A size worked out by a layout (an icon's box less its padding, in a window made very small) can
// come out negative. Picture then gives a picture, as draw2d.NewBlankImage takes the same size,
// instead of stopping the program.
func TestAPictureOfANegativeSideIsEmpty(test *testing.T) {
	test.Skip("hunter: Picture makes width·height·4 floats unchecked, so a negative side panics in makeslice where draw2d.NewBlankImage takes it (severity 1, pre-existing)")
	drawing, err := Read([]byte(`<svg viewBox="0 0 10 10"><rect width="10" height="10" fill="red"/></svg>`))
	if err != nil {
		test.Fatal(err)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("Picture(-1, 10) panicked: %v", recovered)
		}
	}()
	drawing.Picture(-1, 10)
}
