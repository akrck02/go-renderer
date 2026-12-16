package scene

import "math"

// LevelVariation raises and lowers a water surface with one harmonic that differs from place to
// place: at each point the offset is InPhase·cos(Angle) + InQuadrature·sin(Angle), which is
// Amplitude·cos(Angle − Phase) with InPhase = Amplitude·cos(Phase) and InQuadrature =
// Amplitude·sin(Phase). A simulation moves Angle (tides advance it a full turn per period); the
// grids stay the same. Outside the area the values of the nearest edge apply.
type LevelVariation struct {
	MinimumX, MinimumZ float32 // corner of the area (world units)
	MaximumX, MaximumZ float32 // opposite corner; grid values sit at cell centres
	Columns, Rows      int
	InPhase            []float32 // Rows×Columns, row by row from MinimumZ; heights in world units
	InQuadrature       []float32
	Angle              float32 // radians
	Dirty              bool    // the grids changed: backends upload them again (TakeChanges)
	GPU                any
	version            uint64 // the Dirty marks taken so far (TakeChanges)
}

// OffsetAt returns the height of the surface above the water level at a point.
func (variation *LevelVariation) OffsetAt(x, z float32) float32 {
	inPhase, inQuadrature := variation.sample(variation.InPhase, x, z), variation.sample(variation.InQuadrature, x, z)
	angle := float64(variation.Angle)
	return inPhase*float32(math.Cos(angle)) + inQuadrature*float32(math.Sin(angle))
}

// Cells is how many cells the grids have, Columns × Rows, and whether they can be read: false when
// a side is not positive, or either grid holds fewer heights than that. A variation that cannot be
// read leaves the water flat, here and on the GPU.
func (variation *LevelVariation) Cells() (int, bool) {
	heights := min(len(variation.InPhase), len(variation.InQuadrature))
	// each side against the heights before their product, by division: a product of two large
	// sides wraps any int, 32-bit or 64-bit, to a few cells the grids seem to hold
	if variation.Columns <= 0 || variation.Rows <= 0 || variation.Columns > heights || variation.Rows > heights/variation.Columns {
		return 0, false
	}
	return variation.Columns * variation.Rows, true
}

// sample interpolates a grid bilinearly at a point, clamped to the area.
func (variation *LevelVariation) sample(grid []float32, x, z float32) float32 {
	if _, readable := variation.Cells(); !readable {
		return 0
	}
	column := gridCoordinate(x, variation.MinimumX, variation.MaximumX, variation.Columns)
	row := gridCoordinate(z, variation.MinimumZ, variation.MaximumZ, variation.Rows)
	firstColumn, firstRow := cellBelow(column, variation.Columns), cellBelow(row, variation.Rows)
	nextColumn, nextRow := min(firstColumn+1, variation.Columns-1), min(firstRow+1, variation.Rows-1)
	alongColumns, alongRows := column-float32(firstColumn), row-float32(firstRow)
	at := func(row, column int) float32 { return grid[row*variation.Columns+column] }
	top := at(firstRow, firstColumn) + (at(firstRow, nextColumn)-at(firstRow, firstColumn))*alongColumns
	bottom := at(nextRow, firstColumn) + (at(nextRow, nextColumn)-at(nextRow, firstColumn))*alongColumns
	return top + (bottom-top)*alongRows
}

// gridCoordinate converts a position to a fractional cell index (cell centres at whole numbers),
// from 0 to the last cell; 0 for a position that is not a number.
func gridCoordinate(value, minimum, maximum float32, cells int) float32 {
	if maximum <= minimum {
		return 0
	}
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
