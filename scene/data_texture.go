package scene

// DataTexture is a grid of numbers a shading reads on the GPU, as a picture of floats: heights,
// phases, amounts, anything a surface needs to know from place to place. Values holds Rows ×
// Columns cells, row by row, each of Channels numbers (1 to 4, which the shader reads as r, g, b
// and a). Where the grid lies in the world is for the shading to say, through its parameters.
// A program that changes the values sets Dirty, and the backends upload them again
// (TakeChanges).
type DataTexture struct {
	Columns, Rows int
	Channels      int // numbers in each cell, from 1 to MaximumDataChannels
	Values        []float32
	Dirty         bool // the values changed: backends upload them again (TakeChanges)
	GPU           any  // backend handles
	version       uint64
}

// MaximumDataChannels is how many numbers a cell of a DataTexture holds at most: a texel's red,
// green, blue and alpha.
const MaximumDataChannels = 4

// Readable tells whether the texture can be uploaded: its sides are positive, its channels from
// 1 to MaximumDataChannels, and Values holds every cell. A shading whose data texture cannot be
// read is drawn as if the texture were all zeros.
func (texture *DataTexture) Readable() bool {
	if texture.Columns <= 0 || texture.Rows <= 0 || texture.Channels < 1 || texture.Channels > MaximumDataChannels {
		return false
	}
	// each side against the values before their product, by division, as LevelVariation.Cells
	// does: a product of two large sides wraps an int to a few cells the values seem to hold
	cells := len(texture.Values) / texture.Channels
	return texture.Columns <= cells && texture.Rows <= cells/texture.Columns
}
