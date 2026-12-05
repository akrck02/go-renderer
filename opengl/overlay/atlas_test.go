package overlay

import (
	"image"
	"testing"
)

// The atlas and the pictures both rely on the packer for two promises: what it places never
// overlaps, margins included (linear filtering reads one pixel around each picture), and it grows
// the square until its largest side, then refuses.

func TestPlacedRectanglesNeverShareTheirMargins(test *testing.T) {
	packer := shelves{smallestSide: 64, largestSide: 256, margin: 1}
	resize := func(side int) {}
	var placed []image.Rectangle
	for index := range 60 {
		bounds, found := packer.place(10+index%7, 6+index%5, resize)
		if !found {
			test.Fatalf("rectangle %d found no room in a %d-pixel square", index, packer.side)
		}
		outer := bounds.Inset(-packer.margin)
		if !outer.In(image.Rect(0, 0, packer.side, packer.side)) {
			test.Fatalf("rectangle %d with its margin, %v, leaves the %d-pixel square", index, outer, packer.side)
		}
		for _, other := range placed {
			if outer.Overlaps(other.Inset(-packer.margin)) {
				test.Fatalf("%v and %v share their margins", bounds, other)
			}
		}
		placed = append(placed, bounds)
	}
}

func TestTheSquareDoublesUntilItsLargestSideThenRefuses(test *testing.T) {
	packer := shelves{smallestSide: 32, largestSide: 128}
	var sides []int
	resize := func(side int) { sides = append(sides, side) }
	for {
		if _, found := packer.place(30, 30, resize); !found {
			break
		}
	}
	want := []int{32, 64, 128}
	if len(sides) != len(want) || sides[0] != want[0] || sides[1] != want[1] || sides[2] != want[2] {
		test.Fatalf("the square was made %v pixels wide; want %v", sides, want)
	}
	if packer.side != 128 {
		test.Fatalf("a refused place changed the side to %d", packer.side)
	}
}
