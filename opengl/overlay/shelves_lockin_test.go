package overlay

import "testing"

// A rectangle exactly as large as the square, less its margin on both sides, fits without growing.
func TestARectangleThatFillsTheSquareFitsWithoutGrowing(test *testing.T) {
	packer := shelves{side: 64, smallestSide: 64, largestSide: 128, margin: 1}
	grown := false
	bounds, found := packer.place(62, 62, func(int) { grown = true })
	if !found || grown || bounds.Min.X != 1 || bounds.Min.Y != 1 {
		test.Fatalf("a 62-pixel square in a 64-pixel one: placed %v at %v, grown %v", found, bounds, grown)
	}
	if _, found := packer.place(1, 1, func(int) { grown = true }); !found || !grown {
		test.Fatal("one more pixel after a full square did not grow it")
	}
}
