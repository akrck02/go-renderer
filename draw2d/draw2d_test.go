package draw2d

import (
	"errors"
	"fmt"
	"math"
	"testing"
)

func TestAColourIsReadFromItsHexDigits(test *testing.T) {
	if color := MustHex("#ff8000"); color != (Color{1, 128.0 / 255, 0, 1}) {
		test.Fatalf("#ff8000 reads %v", color)
	}
	if MustHex("#00000080")[3] != 128.0/255 {
		test.Fatal("the alpha digits are not read")
	}
	if MustHex("#fff") != (Color{1, 1, 1, 1}) {
		test.Fatal("the short form is not read")
	}
}

// Every form reads the colour its long form does, each short digit twice, and anything but
// hexadecimal digits is refused.
func TestEveryFormOfAColourReadsTheSame(test *testing.T) {
	pairs := [][2]string{{"#abc", "#aabbccff"}, {"#ABC8", "#aabbcc88"}, {"#f008", "#ff000088"},
		{"#12ab9f", "#12AB9Fff"}, {"0a0b0c0d", "#0a0b0c0d"}}
	for _, pair := range pairs {
		if MustHex(pair[0]) != MustHex(pair[1]) {
			test.Errorf("%q reads %v, %q %v", pair[0], MustHex(pair[0]), pair[1], MustHex(pair[1]))
		}
	}
	for _, text := range []string{"#12345g", "#+12345", "#12_345", "#-fff", "#", "#12345", "#123456789"} {
		if _, err := ParseHex(text); err == nil {
			test.Errorf("%q was read as a colour", text)
		}
	}
}

// A colour read where a program draws, frame after frame (draw2d.MustHex("#e8eaf0") in a loop),
// costs no allocation, in every form it may be written.
func TestReadingAColourAllocatesNothing(test *testing.T) {
	for _, text := range []string{"#ff8000", "#00000080", "#fff", "#f008", " e8eaf0 "} {
		if allocations := testing.AllocsPerRun(20, func() { _, _ = ParseHex(text) }); allocations != 0 {
			test.Errorf("reading %q allocated %v times", text, allocations)
		}
	}
}

func TestTwoRectanglesIntersectInTheAreaTheyShare(test *testing.T) {
	first := Rectangle{X: 0, Y: 0, Width: 10, Height: 10}
	second := Rectangle{X: 5, Y: 6, Width: 10, Height: 10}
	if shared := first.Intersect(second); shared != (Rectangle{X: 5, Y: 6, Width: 5, Height: 4}) {
		test.Fatalf("got %v", shared)
	}
	if !first.Intersect(Rectangle{X: 20, Y: 20, Width: 1, Height: 1}).IsEmpty() {
		test.Fatal("rectangles apart share nothing")
	}
}

// A rectangle with no width, or no height, covers no area: a pane folded flat is empty, though
// its other side is long.
func TestARectangleWithNoWidthOrNoHeightIsEmpty(test *testing.T) {
	for _, each := range []struct {
		rectangle Rectangle
		empty     bool
	}{
		{Rectangle{Width: 0, Height: 10}, true},
		{Rectangle{Width: 10, Height: 0}, true},
		{Rectangle{Width: -1, Height: 10}, true},
		{Rectangle{Width: 10, Height: 10}, false},
	} {
		if each.rectangle.IsEmpty() != each.empty {
			test.Errorf("%+v is empty %v, want %v", each.rectangle, each.rectangle.IsEmpty(), each.empty)
		}
	}
}

// A point is inside a rectangle when it is inside both across and down: left and top edges in,
// right and bottom out, so two rectangles side by side never both hold a point.
func TestAPointIsInsideARectangleOnlyWhenInsideBothWays(test *testing.T) {
	area := Rectangle{X: 10, Y: 20, Width: 30, Height: 40}
	for _, each := range []struct {
		name   string
		x, y   float32
		inside bool
	}{
		{"its middle", 25, 40, true},
		{"its top-left corner", 10, 20, true},
		{"left of it, at its height", 5, 40, false},
		{"above it, within its width", 25, 15, false},
		{"its right edge", 40, 40, false},
		{"its bottom edge", 25, 60, false},
	} {
		if area.Contains(each.x, each.y) != each.inside {
			test.Errorf("%s (%v, %v): inside %v, want %v", each.name, each.x, each.y, !each.inside, each.inside)
		}
	}
}

// FuzzAColourReadWritesBackAsItself reads any text as a colour, as a theme file may hold
// anything: what it refuses is InvalidColour, and a colour it reads has every channel between 0
// and 1, and written back in the long form reads as the same colour.
func FuzzAColourReadWritesBackAsItself(f *testing.F) {
	for _, seed := range []string{"#ff8000", "#00000080", "#fff", "#f008", " e8eaf0 ", "#12_345", "#"} {
		f.Add(seed)
	}
	f.Fuzz(func(test *testing.T, text string) {
		color, err := ParseHex(text)
		if err != nil {
			if !errors.Is(err, InvalidColour) {
				test.Fatalf("%q refused with %v, not %s", text, err, InvalidColour.Name())
			}
			return
		}
		written := "#"
		for _, channel := range color {
			if channel < 0 || channel > 1 {
				test.Fatalf("%q reads %v, a channel out of 0 to 1", text, color)
			}
			written += fmt.Sprintf("%02x", int(math.Round(float64(channel)*255)))
		}
		if again := MustHex(written); again != color {
			test.Fatalf("%q reads %v, written back as %q it reads %v", text, color, written, again)
		}
	})
}

// Inset past half a side leaves an empty rectangle, never one of negative size; WithAlpha
// multiplies the colour's own opacity, so a half-clear colour made half clear is a quarter.
func TestInsetNeverGoesNegativeAndWithAlphaMultiplies(test *testing.T) {
	for _, side := range []struct{ width, height, wantWidth, wantHeight float32 }{{10, 4, 4, 0}, {4, 10, 0, 4}} {
		inset := (Rectangle{Width: side.width, Height: side.height}).Inset(3)
		if inset.Width != side.wantWidth || inset.Height != side.wantHeight {
			test.Errorf("a %g × %g rectangle inset by 3 is %v, want %g × %g", side.width, side.height, inset, side.wantWidth, side.wantHeight)
		}
	}
	if color := (Color{1, 1, 1, 0.5}).WithAlpha(0.5); color[3] != 0.25 {
		test.Errorf("alpha = %v, want 0.25", color[3])
	}
}

// Only a colour with an alpha above 0 and finite paints: a NaN or infinite alpha (a sum gone
// wrong) is refused, as 0 and below are.
func TestOnlyAFiniteAlphaAboveZeroIsVisible(test *testing.T) {
	alphas := map[float32]bool{0.5: true, 2: true, 0: false, -1: false,
		float32(math.NaN()): false, float32(math.Inf(1)): false, float32(math.Inf(-1)): false}
	for alpha, visible := range alphas {
		if (Color{1, 1, 1, alpha}).IsVisible() != visible {
			test.Errorf("a colour of alpha %v is visible: %v, want %v", alpha, !visible, visible)
		}
	}
}
