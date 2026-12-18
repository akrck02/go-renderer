package metal

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// A data texture of fewer than four channels reaches the GPU as four floats a cell, its own first
// and zeros after, so a source reads .r, .g, .b and .a whatever the grid holds.
func TestADataTextureIsPackedAsFourFloatsACell(test *testing.T) {
	texture := &scene.DataTexture{Columns: 2, Rows: 1, Channels: 2, Values: []float32{1, 2, 3, 4, 99}}
	texels, columns, rows := packDataTexels(nil, texture)
	if want := []float32{1, 2, 0, 0, 3, 4, 0, 0}; !slices.Equal(texels, want) || columns != 2 || rows != 1 {
		test.Errorf("packed %v, %d × %d; want %v, 2 × 1", texels, columns, rows, want)
	}
}
