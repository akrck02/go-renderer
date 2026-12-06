package scene

import (
	"math"
	"slices"

	"github.com/akrck02/go-renderer/graphics"
)

// groundTriangle is a walkable triangle in world space.
type groundTriangle [3]graphics.Vector

// groundIndex is a sparse grid over the XZ plane holding the triangles of walkable meshes,
// so that height queries only test the few triangles near the point.
type groundIndex struct {
	originX, originZ float32
	cellSize         float32
	triangles        []groundTriangle
	// cellKeys are the cells some triangle touches (cellKey), in increasing order; cellStarts is
	// where each one's triangles begin in cellTriangles, with one more entry for the last one's
	// end. Only cells that hold ground are kept, so ground far apart (an island and a rock a
	// kilometre away) costs no cells in between, and a cell holds a few triangles wherever it is.
	cellKeys      []uint64
	cellStarts    []int32
	cellTriangles []int32
	// large are the triangles that cover too many cells, or lie too far to number theirs: every
	// question tests them
	large []int32
	// coarser indexes the large triangles instead, when they are many (coarserIndex)
	coarser *groundIndex
	// placed are the walkable nodes the index was built from, where they were then
	placed []placedGround
}

// placedGround is a walkable node and where the index found it: its mesh and its world matrix.
type placedGround struct {
	node  *Node
	mesh  *Mesh
	world graphics.Matrix
}

// InvalidateGround drops the ground index; call it after changing walkable meshes' vertices.
// Walkable nodes moved, hidden, shown, added or removed are noticed without it.
func (scene *Scene) InvalidateGround() { scene.ground = nil }

// GroundHeight returns the highest walkable surface at (x, z), before vertical scaling. The index
// it keeps is built again when the walkable nodes are not where it found them: one moved (a
// raft), was hidden (a drawbridge raised) or added, or a node became walkable or stopped being.
func (scene *Scene) GroundHeight(x, z float32) (float32, bool) {
	if scene.ground == nil || !scene.ground.stillPlaced(scene) {
		placed := placedGrounds(scene)
		scene.ground = buildGroundIndex(collectGroundTriangles(placed))
		scene.ground.placed = placed
	}
	return scene.ground.heightAt(x, z)
}

// isGroundSource tells whether the index takes the node's triangles: walkable, and not drawn as
// instances, which are many and move.
func isGroundSource(node *Node) bool { return node.Walkable() && node.Instances == nil }

// placedGrounds lists the scene's visible walkable nodes, in the order Walk visits them.
func placedGrounds(scene *Scene) []placedGround {
	var placed []placedGround
	scene.Walk(func(node *Node, world graphics.Matrix) {
		if isGroundSource(node) {
			placed = append(placed, placedGround{node: node, mesh: node.Mesh, world: world})
		}
	})
	return placed
}

// stillPlaced tells whether the scene's visible walkable nodes are those the index was built
// from, in the same order, with the same meshes, where they were. It walks the scene as Walk
// does, without allocating: GroundHeight asks it at every question.
func (index *groundIndex) stillPlaced(scene *Scene) bool {
	matched := 0
	for _, node := range scene.Nodes {
		if !index.nodeStillPlaced(node, graphics.Identity(), &matched) {
			return false
		}
	}
	return matched == len(index.placed)
}

// nodeStillPlaced checks a visible node and its children against the next placed grounds,
// counting those it matched.
func (index *groundIndex) nodeStillPlaced(node *Node, parentWorld graphics.Matrix, matched *int) bool {
	source := isGroundSource(node)
	if node.Hidden || !source && len(node.Children) == 0 {
		return true // most nodes: nothing walkable here, and no matrix to work out
	}
	world := parentWorld.Multiply(localTransform(node))
	if source {
		if *matched >= len(index.placed) {
			return false // walkable nodes were added
		}
		placed := index.placed[*matched]
		if placed.node != node || placed.mesh != node.Mesh || placed.world != world {
			return false
		}
		*matched++
	}
	for _, child := range node.Children {
		if !index.nodeStillPlaced(child, world, matched) {
			return false
		}
	}
	return true
}

func collectGroundTriangles(placed []placedGround) []groundTriangle {
	triangles := make([]groundTriangle, 0, groundTriangleCount(placed))
	for _, ground := range placed {
		mesh, world := ground.mesh, ground.world
		mesh.ForEachTriangle(func(first, second, third uint32) {
			triangle := groundTriangle{world.Apply(mesh.Vertex(first)), world.Apply(mesh.Vertex(second)), world.Apply(mesh.Vertex(third))}
			if cornersAreFinite(triangle) { // a corner no surface has would size the grid to nothing or forever
				triangles = append(triangles, triangle)
			}
		})
	}
	return triangles
}

// smallestGroundCell is the side of the smallest cell of the ground's grid, in scene units.
const smallestGroundCell = 1e-3

// cornersAreFinite tells whether every corner of the triangle is a finite point.
func cornersAreFinite(triangle groundTriangle) bool {
	return isFinite(triangle[0]) && isFinite(triangle[1]) && isFinite(triangle[2])
}

// groundTriangleCount counts the triangles collectGroundTriangles collects, so their list is made
// once at its size.
func groundTriangleCount(placed []placedGround) int {
	count := 0
	for _, ground := range placed {
		if len(ground.mesh.Indices) > 0 {
			count += len(ground.mesh.Indices) / 3
			continue
		}
		count += ground.mesh.VertexCount() / 3
	}
	return count
}

func buildGroundIndex(triangles []groundTriangle) *groundIndex {
	index := &groundIndex{triangles: triangles}
	if len(triangles) == 0 {
		return index
	}
	minimum, _ := horizontalExtent(triangles)
	index.originX, index.originZ = minimum[0], minimum[1]
	index.cellSize = typicalTriangleSide(triangles)
	index.fillCells(index.cellsTouched())
	if index.coarser = coarserIndex(triangles, index.large); index.coarser != nil {
		index.large = nil
	}
	return index
}

// mostLargeTriangles is the most large triangles every question tests one by one; more get an
// index of their own, with cells sized for them.
const mostLargeTriangles = 16

// coarserIndex indexes the large triangles by themselves, when they are many: ground of many small
// triangles and many large ones (a detailed path across wide fields) sizes its cells for the
// small ones, which put every large one aside. It gives nil when they are few, or when they are
// all the triangles there are, as a coarser grid would put them aside again.
func coarserIndex(triangles []groundTriangle, large []int32) *groundIndex {
	if len(large) <= mostLargeTriangles || len(large) == len(triangles) {
		return nil
	}
	largeTriangles := make([]groundTriangle, len(large))
	for position, number := range large {
		largeTriangles[position] = triangles[number]
	}
	return buildGroundIndex(largeTriangles)
}

// horizontalExtent returns the minimum and maximum x (first value) and z (second value).
func horizontalExtent(triangles []groundTriangle) (minimum, maximum [2]float32) {
	infinity := float32(math.Inf(1))
	minimum, maximum = [2]float32{infinity, infinity}, [2]float32{-infinity, -infinity}
	for _, triangle := range triangles {
		for _, corner := range triangle {
			// plain comparisons: Go's min and max also order NaNs and zeros' signs, which cost a
			// quarter of building an island's index
			if corner[0] < minimum[0] {
				minimum[0] = corner[0]
			}
			if corner[2] < minimum[1] {
				minimum[1] = corner[2]
			}
			if corner[0] > maximum[0] {
				maximum[0] = corner[0]
			}
			if corner[2] > maximum[1] {
				maximum[1] = corner[2]
			}
		}
	}
	return minimum, maximum
}

// triangleExtent is horizontalExtent of one triangle, asked for twice of every triangle (its
// size, then its cells).
func triangleExtent(triangle groundTriangle) (minimum, maximum [2]float32) {
	minimum = [2]float32{triangle[0][0], triangle[0][2]}
	maximum = minimum
	for _, corner := range triangle[1:] {
		// plain comparisons, as in horizontalExtent
		if corner[0] < minimum[0] {
			minimum[0] = corner[0]
		} else if corner[0] > maximum[0] {
			maximum[0] = corner[0]
		}
		if corner[2] < minimum[1] {
			minimum[1] = corner[2]
		} else if corner[2] > maximum[1] {
			maximum[1] = corner[2]
		}
	}
	return minimum, maximum
}

const (
	// mostCellsATriangle is the most cells a triangle is listed in; one that covers more (a sea
	// floor of two triangles under a detailed island) is tested at every question instead.
	mostCellsATriangle = 16
	// farthestCell is the most cells from the ground's corner a cell may be numbered, on either
	// axis, so its column and row fit a cell key's halves.
	farthestCell = 1 << 30
)

// typicalTriangleSide is the median of the triangles' horizontal sizes (the longer of width and
// depth), at least smallestGroundCell: the cells' side, so most triangles touch one to four
// cells, however far apart the ground lies.
func typicalTriangleSide(triangles []groundTriangle) float32 {
	sides := make([]float32, len(triangles))
	for number, triangle := range triangles {
		minimum, maximum := triangleExtent(triangle)
		sides[number] = max(maximum[0]-minimum[0], maximum[1]-minimum[1])
	}
	slices.Sort(sides)
	return max(sides[len(sides)/2], smallestGroundCell)
}

// cellTriangle is a triangle listed in a cell.
type cellTriangle struct {
	key      uint64
	triangle int32
}

// cellsTouched lists each triangle in the cells under it, sorted by cell, and puts the large ones
// aside.
func (index *groundIndex) cellsTouched() []cellTriangle {
	listed, large := index.countCellsTouched()
	touched := make([]cellTriangle, 0, listed)
	index.large = make([]int32, 0, large)
	for number, triangle := range index.triangles {
		firstColumn, firstRow, lastColumn, lastRow, listedInCells := index.cellsOfTriangle(triangle)
		if !listedInCells {
			index.large = append(index.large, int32(number))
			continue
		}
		for row := firstRow; row <= lastRow; row++ {
			for column := firstColumn; column <= lastColumn; column++ {
				touched = append(touched, cellTriangle{key: cellKey(column, row), triangle: int32(number)})
			}
		}
	}
	return sortByCell(touched)
}

// keyDigitBits is the size of the digit sortByCell sorts by at each pass, and keyDigits how many
// such digits a cell key has.
const (
	keyDigitBits = 8
	keyDigits    = 64 / keyDigitBits
)

// sortByCell sorts the listings by cell, keeping each cell's triangles in their order. It sorts
// by one digit of the key at a time, from the lowest, and skips the digits every key shares (most
// of them: the cells of an island need a few bits of column and row): a comparison sort took
// two thirds of building the index.
func sortByCell(touched []cellTriangle) []cellTriangle {
	if len(touched) == 0 {
		return touched
	}
	varying := uint64(0) // the bits where some key differs from the first
	for _, entry := range touched {
		varying |= entry.key ^ touched[0].key
	}
	spare := make([]cellTriangle, len(touched))
	for digit := range keyDigits {
		shift := uint(digit * keyDigitBits)
		if varying>>shift&(1<<keyDigitBits-1) == 0 {
			continue // every key has this digit: already in order by it
		}
		var starts [1 << keyDigitBits]int
		for _, entry := range touched {
			starts[entry.key>>shift&(1<<keyDigitBits-1)]++
		}
		position := 0
		for value, count := range starts {
			starts[value] = position
			position += count
		}
		for _, entry := range touched {
			value := entry.key >> shift & (1<<keyDigitBits - 1)
			spare[starts[value]] = entry
			starts[value]++
		}
		touched, spare = spare, touched
	}
	return touched
}

// countCellsTouched counts the listings cellsTouched makes, and the large triangles, so its
// lists are made once at their size.
func (index *groundIndex) countCellsTouched() (listed, large int) {
	for _, triangle := range index.triangles {
		firstColumn, firstRow, lastColumn, lastRow, listedInCells := index.cellsOfTriangle(triangle)
		if !listedInCells {
			large++
			continue
		}
		listed += (lastColumn - firstColumn + 1) * (lastRow - firstRow + 1)
	}
	return listed, large
}

// cellsOfTriangle is the rectangle of cells a triangle is listed in, and whether it is listed in
// cells at all, not large (mostCellsATriangle, farthestCell).
func (index *groundIndex) cellsOfTriangle(triangle groundTriangle) (firstColumn, firstRow, lastColumn, lastRow int, listed bool) {
	firstColumn, firstRow, lastColumn, lastRow, numbered := index.cellsUnder(triangle)
	columns, rows := lastColumn-firstColumn+1, lastRow-firstRow+1
	// each side is checked before their product: a sea floor's would pass a 32-bit int's range
	// (the 3DS), wrap below zero and pass for a few cells
	listed = numbered && columns <= mostCellsATriangle && rows <= mostCellsATriangle && columns*rows <= mostCellsATriangle
	return firstColumn, firstRow, lastColumn, lastRow, listed
}

// fillCells keeps the sorted list of triangles by cell as the index's three lists.
func (index *groundIndex) fillCells(touched []cellTriangle) {
	cells := 0
	for position, entry := range touched {
		if position == 0 || entry.key != touched[position-1].key {
			cells++
		}
	}
	index.cellKeys = make([]uint64, 0, cells)
	index.cellStarts = make([]int32, 0, cells+1)
	index.cellTriangles = make([]int32, len(touched))
	for position, entry := range touched {
		index.cellTriangles[position] = entry.triangle
		if position == 0 || entry.key != touched[position-1].key {
			index.cellKeys = append(index.cellKeys, entry.key)
			index.cellStarts = append(index.cellStarts, int32(position))
		}
	}
	index.cellStarts = append(index.cellStarts, int32(len(touched)))
}

// cellKey numbers a cell by its column and row, in the order the cells are kept.
func cellKey(column, row int) uint64 { return uint64(row)<<32 | uint64(column) }

// cellsUnder is the rectangle of cells a triangle's horizontal extent covers; numbered is false
// when it lies farther than farthestCell cells from the ground's corner.
func (index *groundIndex) cellsUnder(triangle groundTriangle) (firstColumn, firstRow, lastColumn, lastRow int, numbered bool) {
	minimum, maximum := triangleExtent(triangle)
	firstColumn, firstRow, numbered = index.cellOf(minimum[0], minimum[1])
	lastColumn, lastRow, lastNumbered := index.cellOf(maximum[0], maximum[1])
	return firstColumn, firstRow, lastColumn, lastRow, numbered && lastNumbered
}

// cellOf is the cell under a point, and whether it can be numbered: within farthestCell of the
// ground's corner on both axes.
func (index *groundIndex) cellOf(x, z float32) (column, row int, numbered bool) {
	columnAt := math.Floor(float64(x-index.originX) / float64(index.cellSize))
	rowAt := math.Floor(float64(z-index.originZ) / float64(index.cellSize))
	if !(columnAt >= 0 && columnAt < farthestCell && rowAt >= 0 && rowAt < farthestCell) {
		return 0, 0, false
	}
	return int(columnAt), int(rowAt), true
}

func (index *groundIndex) heightAt(x, z float32) (float32, bool) {
	highest, found := float32(math.Inf(-1)), false
	consider := func(triangles []int32) {
		for _, triangleNumber := range triangles {
			if height, inside := heightOnTriangle(index.triangles[triangleNumber], x, z); inside && height > highest {
				highest, found = height, true
			}
		}
	}
	if column, row, numbered := index.cellOf(x, z); numbered {
		if position, held := slices.BinarySearch(index.cellKeys, cellKey(column, row)); held {
			consider(index.cellTriangles[index.cellStarts[position]:index.cellStarts[position+1]])
		}
	}
	consider(index.large)
	if index.coarser == nil {
		return highest, found
	}
	if height, inside := index.coarser.heightAt(x, z); inside && (!found || height > highest) {
		highest, found = height, true
	}
	return highest, found
}

// heightOnTriangle interpolates the triangle height at (x, z) with barycentric weights.
func heightOnTriangle(triangle groundTriangle, x, z float32) (float32, bool) {
	first, second, third := triangle[0], triangle[1], triangle[2]
	denominator := (second[2]-third[2])*(first[0]-third[0]) + (third[0]-second[0])*(first[2]-third[2])
	if denominator == 0 {
		return 0, false
	}
	weightFirst := ((second[2]-third[2])*(x-third[0]) + (third[0]-second[0])*(z-third[2])) / denominator
	weightSecond := ((third[2]-first[2])*(x-third[0]) + (first[0]-third[0])*(z-third[2])) / denominator
	weightThird := 1 - weightFirst - weightSecond
	const tolerance = -1e-4
	if weightFirst < tolerance || weightSecond < tolerance || weightThird < tolerance {
		return 0, false
	}
	return weightFirst*first[1] + weightSecond*second[1] + weightThird*third[1], true
}
