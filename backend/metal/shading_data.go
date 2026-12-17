package metal

import (
	"github.com/akrck02/go-renderer/internal/fitting"
	"github.com/akrck02/go-renderer/scene"
)

// largestTextureSide is the widest texture every Mac's GPU takes, in texels a side.
const largestTextureSide = 16384

// texelChannels is how many floats a texel of a data texture holds on the GPU (RGBA32Float): a
// cell's channels, the ones it lacks left at zero.
const texelChannels = 4

// packDataTexels appends a readable data texture's cells as texels of four floats, fitted to the
// largest texture, and gives its sides.
func packDataTexels(into []float32, texture *scene.DataTexture) (texels []float32, columns, rows int) {
	cells := texture.Columns * texture.Rows * texture.Channels
	values, columns, rows := fitting.ShrinkGrid(texture.Values[:cells], texture.Channels, texture.Columns, texture.Rows, largestTextureSide)
	for cell := 0; cell+texture.Channels <= len(values); cell += texture.Channels {
		var texel [texelChannels]float32
		copy(texel[:], values[cell:cell+texture.Channels])
		into = append(into, texel[:]...)
	}
	return into, columns, rows
}
