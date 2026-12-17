package water

import (
	"math"

	"github.com/akrck02/go-renderer/scene"
)

// Tide raises and lowers the sea with one harmonic that differs from place to place. At each
// point the sea is InPhase·cos(Angle) + InQuadrature·sin(Angle) above its level. That is
// Amplitude·cos(Angle − Phase), with InPhase = Amplitude·cos(Phase) and InQuadrature =
// Amplitude·sin(Phase). A simulation turns the angle (Sea.SetTideAngle: a full turn per tidal
// period); the grids stay the same. Outside the area the values of the nearest edge apply.
type Tide struct {
	MinimumX, MinimumZ float32 // corner of the area (world units)
	MaximumX, MaximumZ float32 // opposite corner; grid values sit at cell centres
	Columns, Rows      int
	InPhase            []float32 // Rows×Columns, row by row from MinimumZ; heights in world units
	InQuadrature       []float32
	Angle              float32 // radians: where the tide starts
}

// tideChannels is how many numbers each cell of the tide's data texture holds: the harmonic in
// phase and in quadrature.
const tideChannels = 2

// OffsetAt is how far the tide lifts the sea above its level at a point, at an angle.
func (tide *Tide) OffsetAt(x, z, angle float32) float32 {
	inPhase, inQuadrature := tide.sample(tide.InPhase, x, z), tide.sample(tide.InQuadrature, x, z)
	return inPhase*float32(math.Cos(float64(angle))) + inQuadrature*float32(math.Sin(float64(angle)))
}

// Cells is how many cells the grids have, Columns × Rows, and whether they can be read: false when
// a side is not positive, either grid holds fewer heights than that, or the area has no width or
// no depth. A tide that cannot be read leaves the sea flat, here and on the GPU.
func (tide *Tide) Cells() (int, bool) {
	heights := min(len(tide.InPhase), len(tide.InQuadrature))
	// each side against the heights before their product, by division: a product of two large
	// sides wraps any int, 32-bit or 64-bit, to a few cells the grids seem to hold
	if tide.Columns <= 0 || tide.Rows <= 0 || tide.Columns > heights || tide.Rows > heights/tide.Columns {
		return 0, false
	}
	if !(tide.MaximumX > tide.MinimumX) || !(tide.MaximumZ > tide.MinimumZ) { // NaN too
		return 0, false
	}
	return tide.Columns * tide.Rows, true
}

// dataTexture packs the two grids as the two channels of one data texture, which the sea's
// shading reads on the GPU; nil when the grids cannot be read.
func (tide *Tide) dataTexture() *scene.DataTexture {
	cells, readable := tide.Cells()
	if !readable {
		return nil
	}
	values := make([]float32, tideChannels*cells)
	for cell := range cells {
		values[tideChannels*cell], values[tideChannels*cell+1] = tide.InPhase[cell], tide.InQuadrature[cell]
	}
	return &scene.DataTexture{Columns: tide.Columns, Rows: tide.Rows, Channels: tideChannels, Values: values}
}

// sample interpolates a grid bilinearly at a point, clamped to the area.
func (tide *Tide) sample(grid []float32, x, z float32) float32 {
	if _, readable := tide.Cells(); !readable {
		return 0
	}
	column := gridCoordinate(x, tide.MinimumX, tide.MaximumX, tide.Columns)
	row := gridCoordinate(z, tide.MinimumZ, tide.MaximumZ, tide.Rows)
	firstColumn, firstRow := cellBelow(column, tide.Columns), cellBelow(row, tide.Rows)
	nextColumn, nextRow := min(firstColumn+1, tide.Columns-1), min(firstRow+1, tide.Rows-1)
	alongColumns, alongRows := column-float32(firstColumn), row-float32(firstRow)
	at := func(row, column int) float32 { return grid[row*tide.Columns+column] }
	top := at(firstRow, firstColumn) + (at(firstRow, nextColumn)-at(firstRow, firstColumn))*alongColumns
	bottom := at(nextRow, firstColumn) + (at(nextRow, nextColumn)-at(nextRow, firstColumn))*alongColumns
	return top + (bottom-top)*alongRows
}

// gridCoordinate converts a position to a fractional cell index (cell centres at whole numbers),
// from 0 to the last cell; 0 for a position that is not a number. The area must have a width
// (Tide.Cells).
func gridCoordinate(value, minimum, maximum float32, cells int) float32 {
	coordinate := (value-minimum)/(maximum-minimum)*float32(cells) - 0.5
	if !(coordinate > 0) { // NaN too: math.Max and math.Min pass it on, and it has no cell
		return 0
	}
	return float32(math.Min(float64(cells-1), float64(coordinate)))
}

// cellBelow is the whole cell at or below a grid coordinate, at most the last one: past 2^24
// cells a float32 rounds the last cell's number up, to one past it.
func cellBelow(coordinate float32, cells int) int {
	return min(int(coordinate), cells-1)
}
