package scene

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// Hunter q, round 120: since b72 the ground keeps only the cells that hold triangles, found by a
// key of column and row, sorted a byte of the key at a time.

// steppingStones are small walkable triangles, one a metre wide at each place, each at its own
// height, all below zero on both axes.
func steppingStones(places [][2]float32) *Scene {
	mesh := &Mesh{Ground: true}
	for number, place := range places {
		x, z, height := place[0], place[1], float32(number)
		first := uint32(len(mesh.Positions) / 3)
		mesh.Positions = append(mesh.Positions, x, height, z, x+1, height, z, x, height, z+1)
		mesh.Indices = append(mesh.Indices, first, first+2, first+1)
	}
	world := New()
	world.Nodes = []*Node{{Transform: graphics.Identity(), Mesh: mesh}}
	return world
}

// Stones spread over more than 256 columns and rows (so the keys differ in more than their lowest
// byte), on both diagonals and below zero, are each found at their own height, and the water
// between them is not ground.
func TestStonesAcrossManyCellsAreEachFoundAtTheirHeight(test *testing.T) {
	var places [][2]float32
	for step := range 300 {
		places = append(places, [2]float32{float32(-1000 + 3*step), float32(-1000 + 3*step)})
		places = append(places, [2]float32{float32(-1000 + 3*step), float32(-1000 + 3*(299-step))})
	}
	world := steppingStones(places)
	for number, place := range places {
		height, found := world.GroundHeight(place[0]+0.25, place[1]+0.25)
		if !found || height != float32(number) {
			test.Fatalf("stone %d at %v is at %v, %v", number, place, height, found)
		}
	}
	if _, found := world.GroundHeight(-1000+1.5, -1000+1.5); found {
		test.Error("the water between two stones is ground")
	}
}
