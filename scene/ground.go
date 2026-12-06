package scene

import (
	"math"
	"slices"

	"github.com/akrck02/go-renderer/graphics"
)

// groundTriangle is a walkable triangle in world space.
type groundTriangle [3]graphics.Vector

// groundIndex is a uniform grid over the XZ plane holding the triangles of walkable meshes,
// so that height queries only test the few triangles near the point.
type groundIndex struct {
	originX, originZ float32
	cellSize         float32
	columns, rows    int
	triangles        []groundTriangle
	// cellTriangles holds the triangles each cell touches, cell after cell, and cellStarts where
	// each cell's begin in it (one more entry than the cells, for the last one's end): two lists
	// instead of one per cell, which cost an island thousands of allocations at the first look.
	cellStarts    []int32
	cellTriangles []int32
}

// InvalidateGround drops the ground index; call it after changing walkable meshes.
func (scene *Scene) InvalidateGround() { scene.ground = nil }

// GroundHeight returns the highest walkable surface at (x, z), before vertical scaling.
func (scene *Scene) GroundHeight(x, z float32) (float32, bool) {
	if scene.ground == nil {
		scene.ground = buildGroundIndex(collectGroundTriangles(scene))
	}
	return scene.ground.heightAt(x, z)
}

func collectGroundTriangles(scene *Scene) []groundTriangle {
	triangles := make([]groundTriangle, 0, groundTriangleCount(scene))
	scene.Walk(func(node *Node, world graphics.Matrix) {
		if node.Mesh == nil || !node.Mesh.Ground || node.Instances != nil {
			return
		}
		mesh := node.Mesh
		mesh.ForEachTriangle(func(first, second, third uint32) {
			triangle := groundTriangle{world.Apply(mesh.Vertex(first)), world.Apply(mesh.Vertex(second)), world.Apply(mesh.Vertex(third))}
			if cornersAreFinite(triangle) { // a corner no surface has would size the grid to nothing or forever
				triangles = append(triangles, triangle)
			}
		})
	})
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
func groundTriangleCount(scene *Scene) int {
	count := 0
	scene.Walk(func(node *Node, _ graphics.Matrix) {
		if node.Mesh == nil || !node.Mesh.Ground || node.Instances != nil {
			return
		}
		if len(node.Mesh.Indices) > 0 {
			count += len(node.Mesh.Indices) / 3
			return
		}
		count += node.Mesh.VertexCount() / 3
	})
	return count
}

func buildGroundIndex(triangles []groundTriangle) *groundIndex {
	index := &groundIndex{triangles: triangles}
	if len(triangles) == 0 {
		return index
	}
	minimum, maximum := horizontalExtent(triangles)
	index.chooseGridLayout(minimum, maximum, len(triangles))
	index.assignTrianglesToCells()
	return index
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

// chooseGridLayout sizes the cells so that each holds about four triangles on average.
func (index *groundIndex) chooseGridLayout(minimum, maximum [2]float32, triangleCount int) {
	width, depth := float64(maximum[0]-minimum[0]), float64(maximum[1]-minimum[1])
	cellSize := math.Max(math.Sqrt(width*depth*4/float64(triangleCount)), smallestGroundCell)
	// ground with almost no width or depth (a long road on a line) has almost no area: its cells
	// are made at least so large that each side holds about twice the square root of the
	// triangles, so the grid has a few cells a triangle, not millions
	mostCellsASide := 2*math.Sqrt(float64(triangleCount)) + 1
	index.cellSize = float32(max(cellSize, width/mostCellsASide, depth/mostCellsASide))
	index.originX, index.originZ = minimum[0], minimum[1]
	index.columns = int((maximum[0]-minimum[0])/index.cellSize) + 1
	index.rows = int((maximum[1]-minimum[1])/index.cellSize) + 1
}

// assignTrianglesToCells lists the triangles each cell touches: it counts them first, so both
// lists are made once at their size.
func (index *groundIndex) assignTrianglesToCells() {
	index.cellStarts = make([]int32, index.columns*index.rows+1)
	for _, triangle := range index.triangles {
		firstColumn, firstRow, lastColumn, lastRow := index.cellsUnder(triangle)
		for row := firstRow; row <= lastRow; row++ {
			for column := firstColumn; column <= lastColumn; column++ {
				index.cellStarts[row*index.columns+column+1]++
			}
		}
	}
	for cell := range index.columns * index.rows {
		index.cellStarts[cell+1] += index.cellStarts[cell]
	}
	index.cellTriangles = make([]int32, index.cellStarts[len(index.cellStarts)-1])
	filled := slices.Clone(index.cellStarts[:len(index.cellStarts)-1]) // where each cell's next goes
	for triangleNumber, triangle := range index.triangles {
		firstColumn, firstRow, lastColumn, lastRow := index.cellsUnder(triangle)
		for row := firstRow; row <= lastRow; row++ {
			for column := firstColumn; column <= lastColumn; column++ {
				cell := row*index.columns + column
				index.cellTriangles[filled[cell]] = int32(triangleNumber)
				filled[cell]++
			}
		}
	}
}

// cellsUnder is the rectangle of cells a triangle's horizontal extent covers, within the grid.
func (index *groundIndex) cellsUnder(triangle groundTriangle) (firstColumn, firstRow, lastColumn, lastRow int) {
	minimum, maximum := horizontalExtent([]groundTriangle{triangle})
	firstColumn, firstRow = index.cellOf(minimum[0], minimum[1])
	lastColumn, lastRow = index.cellOf(maximum[0], maximum[1])
	return firstColumn, firstRow, min(lastColumn, index.columns-1), min(lastRow, index.rows-1)
}

func (index *groundIndex) cellOf(x, z float32) (column, row int) {
	return int((x - index.originX) / index.cellSize), int((z - index.originZ) / index.cellSize)
}

func (index *groundIndex) heightAt(x, z float32) (float32, bool) {
	if index.columns == 0 {
		return 0, false
	}
	column, row := index.cellOf(x, z)
	if column < 0 || row < 0 || column >= index.columns || row >= index.rows {
		return 0, false
	}
	highest, found := float32(math.Inf(-1)), false
	cell := row*index.columns + column
	for _, triangleNumber := range index.cellTriangles[index.cellStarts[cell]:index.cellStarts[cell+1]] {
		if height, inside := heightOnTriangle(index.triangles[triangleNumber], x, z); inside && height > highest {
			highest, found = height, true
		}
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
