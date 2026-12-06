package draw2d

import "testing"

// A system asking for less transparency draws its glass without blur: such a backdrop is no
// command at all, so it costs nothing to draw.
func TestABackdropWithoutBlurIsLeftOut(test *testing.T) {
	var list List
	list.Backdrop(Rectangle{X: 10, Y: 10, Width: 100, Height: 100}, 8, 0)
	if !list.IsEmpty() {
		test.Fatal("no blur, no backdrop: a system asking for less transparency costs nothing")
	}
}
