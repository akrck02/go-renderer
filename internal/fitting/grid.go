package fitting

// ShrinkGrid scales a grid of values down so neither side is longer than largestSide: a texture a
// device can take. The grid holds channels values a cell, row by row; each side shrinks on its
// own (a grid covers its area whatever its shape, as a water's tides do), and each new cell is the
// average of the area of the grid it covers. It gives the grid itself, and its sides, when it
// already fits.
func ShrinkGrid(values []float32, channels, columns, rows, largestSide int) ([]float32, int, int) {
	targetColumns, targetRows := min(columns, largestSide), min(rows, largestSide)
	if targetColumns == columns && targetRows == rows {
		return values, columns, rows
	}
	across := gridAxis{count: columns, target: targetColumns, lines: rows, cellStep: 1, lineStep: columns, targetCellStep: 1, targetLineStep: targetColumns}
	narrowed := across.shrink(values, channels)
	down := gridAxis{count: rows, target: targetRows, lines: targetColumns, cellStep: targetColumns, lineStep: 1, targetCellStep: targetColumns, targetLineStep: 1}
	return down.shrink(narrowed, channels), targetColumns, targetRows
}

// gridAxis is one axis of a grid to shrink: count cells to target along it, in each of lines
// lines across it, where a cell's place is line × lineStep + cell × cellStep, in the grid and in
// the shrunk grid (targetLineStep, targetCellStep).
type gridAxis struct {
	count, target, lines           int
	cellStep, lineStep             int
	targetCellStep, targetLineStep int
}

// shrink averages the cells of every line into the target's, each weighed by how much of the new
// cell it covers.
func (axis gridAxis) shrink(values []float32, channels int) []float32 {
	shrunk := make([]float32, axis.target*axis.lines*channels)
	cellsPerTarget := float64(axis.count) / float64(axis.target)
	for line := range axis.lines {
		for target := range axis.target {
			start, end := float64(target)*cellsPerTarget, float64(target+1)*cellsPerTarget
			into := (line*axis.targetLineStep + target*axis.targetCellStep) * channels
			for cell := int(start); cell < axis.count && float64(cell) < end; cell++ {
				weight := (min(end, float64(cell+1)) - max(start, float64(cell))) / cellsPerTarget
				from := (line*axis.lineStep + cell*axis.cellStep) * channels
				for channel := range channels {
					shrunk[into+channel] += float32(weight) * values[from+channel]
				}
			}
		}
	}
	return shrunk
}
