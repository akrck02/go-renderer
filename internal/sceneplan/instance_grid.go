package sceneplan

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// instancesPerCell is roughly how many instances each cell of an instance grid holds.
const instancesPerCell = 64

// maximumCellsPerSide limits the grid of very large instance sets.
const maximumCellsPerSide = 128

// instanceGrid sorts the instances of a node into square cells over the ground plane, so each
// frame the renderer can skip the cells outside the view and choose a level of detail per cell.
// Everything is in the node's own coordinates; the node may move.
type instanceGrid struct {
	cells  []instanceCell
	packed []float32 // FloatsPerInstance values per instance, ordered by cell
	slots  []int     // position of each instance in packed
	cellOf []int     // cell of each instance
	// numbers is room for a number per cell of the whole square, empty ones included, which
	// rebuild counts in and renumbers with: kept, so rebuilding allocates nothing
	numbers []int
}

// instanceCell is a group of nearby instances.
type instanceCell struct {
	bounds  box     // around the instances' meshes
	first   int     // first instance of the cell in packed
	count   int     // instances in the cell
	largest float32 // size (box diagonal) of the largest instance
}

// buildInstanceGrid groups the instances by cell; meshBounds is the box of the instanced mesh.
func buildInstanceGrid(instances *scene.Instances, meshBounds box) *instanceGrid {
	grid := &instanceGrid{}
	grid.rebuild(instances, meshBounds)
	return grid
}

// rebuild groups the instances by cell anew, into the storage the grid already holds: instances
// that all move every frame (a flock, traffic) are grouped again without allocating. Each slice is
// zeroed to its new length in its own room (append of a make is grown in place, with no copy made).
func (grid *instanceGrid) rebuild(instances *scene.Instances, meshBounds box) {
	count := len(instances.Transforms)
	perSide := cellsPerSide(count)
	area := originsArea(instances.Transforms)
	grid.cellOf = append(grid.cellOf[:0], make([]int, count)...)
	cells := append(grid.cells[:0], make([]instanceCell, perSide*perSide)...)
	for instance, transform := range instances.Transforms {
		grid.cellOf[instance] = cellIndex(transform, area, perSide)
		cells[grid.cellOf[instance]].count++
	}
	assignFirstInstances(cells)
	grid.packed = append(grid.packed[:0], make([]float32, count*FloatsPerInstance)...)
	grid.slots = append(grid.slots[:0], make([]int, count)...)
	filled := append(grid.numbers[:0], make([]int, len(cells))...)
	for instance, cell := range grid.cellOf {
		position := cells[cell].first + filled[cell]
		filled[cell]++
		grid.slots[instance] = position
		packInstance(instances, instance, grid.packed[position*FloatsPerInstance:])
	}
	measureCells(cells, grid.packed, meshBounds)
	renumbered := filled // the counts are done with: the same room numbers the cells kept
	grid.cells, grid.numbers = nonEmptyCells(cells, renumbered), renumbered
	for instance, cell := range grid.cellOf {
		grid.cellOf[instance] = renumbered[cell]
	}
}

// updateInstance writes a changed instance in its place and widens its cell to contain it (an
// instance keeps its cell even if it moves away; the cell box grows). It returns the cell.
func (grid *instanceGrid) updateInstance(instances *scene.Instances, instance int, meshBounds box) int {
	slot := grid.slots[instance]
	packInstance(instances, instance, grid.packed[slot*FloatsPerInstance:])
	grid.cells[grid.cellOf[instance]].widen(meshBounds.transformed(instances.Transforms[instance], 1))
	return grid.cellOf[instance]
}

func cellsPerSide(count int) int {
	perSide := int(math.Ceil(math.Sqrt(float64(count) / instancesPerCell)))
	return int(math.Max(1, math.Min(maximumCellsPerSide, float64(perSide))))
}

// originsArea returns the box around the instance positions that are numbers: Go's min and max
// keep a NaN, and one instance at NaN would make the whole area NaN, every instance one cell's.
func originsArea(transforms []graphics.Matrix) box {
	area := emptyBox()
	for _, transform := range transforms {
		origin := graphics.Vector{transform[12], transform[13], transform[14], 1}
		if isFinite(origin[0]) && isFinite(origin[1]) && isFinite(origin[2]) {
			area.include(origin)
		}
	}
	return area
}

// cellIndex returns the cell of an instance from its position on the ground plane.
func cellIndex(transform graphics.Matrix, area box, perSide int) int {
	column := cellCoordinate(transform[12], area.minimum[0], area.maximum[0], perSide)
	row := cellCoordinate(transform[14], area.minimum[2], area.maximum[2], perSide)
	return row*perSide + column
}

func cellCoordinate(value, minimum, maximum float32, perSide int) int {
	extent := maximum - minimum
	if !(extent > 0) || !isFinite(value) {
		return 0 // one place, no place, or an instance not at a number: the first cell
	}
	coordinate := int(float32(perSide) * (value - minimum) / extent)
	return min(max(coordinate, 0), perSide-1)
}

// assignFirstInstances gives each cell the start of its range, in cell order.
func assignFirstInstances(cells []instanceCell) {
	next := 0
	for index := range cells {
		cells[index].first = next
		next += cells[index].count
	}
}

// measureCells computes the box and the largest instance of every cell.
func measureCells(cells []instanceCell, packed []float32, meshBounds box) {
	for index := range cells {
		cell := &cells[index]
		cell.bounds = emptyBox()
		for instance := cell.first; instance < cell.first+cell.count; instance++ {
			cell.widen(meshBounds.transformed(unpackTransform(packed, instance), 1))
		}
	}
}

// widen grows a cell to hold an instance's box. A box that is not finite (an instance moved by a
// NaN) is left out: merged, it would make the cell's box NaN, which passes every visibility test,
// and its size NaN, which picks the finest level, for every instance of the cell.
func (cell *instanceCell) widen(instanceBounds box) {
	instanceBounds = finiteOrEmpty(instanceBounds)
	if instanceBounds.isEmpty() {
		return
	}
	cell.bounds.merge(instanceBounds)
	cell.largest = max(cell.largest, instanceBounds.diagonal())
}

func unpackTransform(packed []float32, instance int) graphics.Matrix {
	var transform graphics.Matrix
	copy(transform[:], packed[instance*FloatsPerInstance:instance*FloatsPerInstance+16])
	return transform
}

// nonEmptyCells drops the empty cells, in place, and writes the new number of every old cell into
// renumbered, which has room for one per cell.
func nonEmptyCells(cells []instanceCell, renumbered []int) []instanceCell {
	kept := cells[:0] // never past the cell read, so the cells are moved down in place
	for index, cell := range cells {
		renumbered[index] = len(kept)
		if cell.count > 0 {
			kept = append(kept, cell)
		}
	}
	return kept
}

// packInstance writes the matrix and the color of one instance (white when missing).
func packInstance(instances *scene.Instances, instance int, destination []float32) {
	transform := instances.Transforms[instance]
	copy(destination[0:16], transform[:])
	color := graphics.Vector{1, 1, 1, 1}
	if instance < len(instances.Colors) {
		color = instances.Colors[instance]
	}
	copy(destination[16:20], color[:])
}

// bounds is the box round all the grid's instances.
func (grid *instanceGrid) bounds() box {
	all := emptyBox()
	for _, cell := range grid.cells {
		all.merge(cell.bounds)
	}
	return all
}
