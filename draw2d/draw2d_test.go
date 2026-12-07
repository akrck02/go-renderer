package draw2d

import "testing"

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
