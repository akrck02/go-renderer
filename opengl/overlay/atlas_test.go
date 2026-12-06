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

// A packer grows to its own maximum, or to the device's largest side when that is less, and is
// first made at its initial side, or at that largest one when that is less.
func TestThePackersSidesAreTheSmallerOfItsOwnAndTheDevices(test *testing.T) {
	cases := []struct {
		largest            int
		smallest, greatest int
	}{
		{largest: 16384, smallest: 512, greatest: 8192}, // a desktop: the packer's own
		{largest: 2048, smallest: 512, greatest: 2048},  // a phone
		{largest: 256, smallest: 256, greatest: 256},    // a device smaller than the first side
		{largest: 0, smallest: 0, greatest: 0},          // a device that could not say
	}
	for _, each := range cases {
		packer := shelves{}
		packer.limit(512, 8192, each.largest)
		if packer.smallestSide != each.smallest || packer.largestSide != each.greatest {
			test.Errorf("on a device of %d the sides are %d to %d, want %d to %d",
				each.largest, packer.smallestSide, packer.largestSide, each.smallest, each.greatest)
		}
	}
}
