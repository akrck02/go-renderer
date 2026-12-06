package sceneplan

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// The two grids of a water variation are packed cell by cell, in-phase then in-quadrature, as the
// two channels of a texture of Columns × Rows.
func TestHarmonicsArePackedCellByCell(test *testing.T) {
	variation := &scene.LevelVariation{Columns: 2, Rows: 1, InPhase: []float32{1, 2}, InQuadrature: []float32{3, 4}}
	if packed := InterleaveHarmonics(variation); !slices.Equal(packed, []float32{1, 3, 2, 4}) {
		test.Errorf("packed %v, want [1 3 2 4]", packed)
	}
}

// A variation whose grids cannot be read packs nothing, and the water stays flat: sides past
// 65,536 multiplied in a 32-bit int (the 3DS, the browser) wrapped below zero or to a few cells,
// and making the texture's data panicked, or 4 billion cells were asked for.
func TestHarmonicsOfAGridThatCannotBeReadAreNothing(test *testing.T) {
	const side = 1<<16 + 1
	grid := make([]float32, 1<<17+1) // as many heights as side × side leaves once wrapped in 32 bits
	cases := map[string]*scene.LevelVariation{
		"sides past an int":    {Columns: side, Rows: side, InPhase: grid, InQuadrature: grid},
		"a side below zero":    {Columns: -2, Rows: -2, InPhase: grid, InQuadrature: grid},
		"grids that are short": {Columns: 4, Rows: 4, InPhase: []float32{1}, InQuadrature: []float32{1}},
	}
	for name, variation := range cases {
		if packed := InterleaveHarmonics(variation); packed != nil {
			test.Errorf("%s: packed %d values, want none", name, len(packed))
		}
	}
}
