package scene

import (
	"math/rand/v2"
	"runtime"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// bumpyGround is a walkable grid of side × side squares with heights from a fixed seed, and some
// long thin triangles across it, which cover many cells each.
func bumpyGround(side int) *Mesh {
	random := rand.New(rand.NewPCG(1, 2))
	mesh := &Mesh{Ground: true}
	for row := range side + 1 {
		for column := range side + 1 {
			mesh.Positions = append(mesh.Positions, float32(column), random.Float32()*4, float32(row))
		}
	}
	for row := range side {
		for column := range side {
			corner := uint32(row*(side+1) + column)
			below := corner + uint32(side+1)
			mesh.Indices = append(mesh.Indices, corner, corner+1, below+1, corner, below+1, below)
		}
	}
	mesh.Indices = append(mesh.Indices, 0, uint32(side), uint32(side*(side+1)+side)) // across the whole grid
	return mesh
}

// The ground index is only a faster way to find the triangles under a point: at any point it
// gives the height the highest of all the ground's triangles there gives.
func TestTheGroundIndexFindsTheHeightEveryTriangleGives(test *testing.T) {
	const side = 30
	world := New()
	world.Nodes = []*Node{{Mesh: bumpyGround(side)}}
	triangles := collectGroundTriangles(placedGrounds(world), false)
	random := rand.New(rand.NewPCG(3, 4))
	for range 2000 {
		x, z := random.Float32()*(side+2)-1, random.Float32()*(side+2)-1
		want, wantFound := float32(0), false
		for _, triangle := range triangles {
			if height, inside := heightOnTriangle(triangle, x, z); inside && (!wantFound || height > want) {
				want, wantFound = height, true
			}
		}
		height, found := world.GroundHeight(x, z)
		if found != wantFound || found && height != want {
			test.Fatalf("at (%v, %v) the index finds %v (%v), every triangle %v (%v)", x, z, height, found, want, wantFound)
		}
	}
}

// mostGroundAllocations is the most allocations building the ground index takes, however many
// triangles and cells: the index itself, the walkable nodes, the triangles, their sizes, their
// listings by cell, the large ones and the cells' three lists, each made once at its size, and
// one to spare.
const mostGroundAllocations = 10

// A program that first asks for the ground (the viewer's camera, at its first frame) waits for the
// index to be built: it is made of a few lists, not one per cell, which made the sample island
// allocate 17,000 times in its first frame.
func TestBuildingTheGroundIndexTakesAFewAllocations(test *testing.T) {
	world := New()
	world.Nodes = []*Node{{Mesh: bumpyGround(60)}}
	// the process's first collection starts the collector's own workers, which allocate: run one
	// before measuring, so the count is the index's alone, whatever ran before this test
	runtime.GC()
	allocations := testing.AllocsPerRun(5, func() {
		world.InvalidateGround()
		world.GroundHeight(1, 1)
	})
	if allocations > mostGroundAllocations {
		test.Errorf("building the index of %d triangles allocated %v times, want at most %d", 2*60*60+1, allocations, mostGroundAllocations)
	}
}

// Walkable ground with no depth at all (an upright wall along a line, marked as ground) has no
// area to share among cells: its grid is still a few cells a triangle, where sizing them by the
// area made them a thousandth of a unit and asked for a trillion.
func TestGroundAlongALineMakesAFewCells(test *testing.T) {
	world := New()
	world.Nodes = []*Node{{Mesh: &Mesh{Ground: true, Positions: []float32{0, 0, 0, 1e9, 0, 0, 0, 10, 0}}}}
	world.GroundHeight(1, 0)
	if cells := len(world.ground.cellKeys); cells > mostCellsATriangle*len(world.ground.triangles) {
		test.Errorf("ground along a line has %d cells for %d triangles", cells, len(world.ground.triangles))
	}
}

// mostTrianglesACell is the most triangles a cell of a grid of equal squares holds: the two of
// its own square and those of the squares around that reach into it, with room to spare.
const mostTrianglesACell = 16

// Dense ground with one small triangle far away still has small cells: the grid is sized by the
// triangles, not by how far apart they lie, where it put the whole island in one cell and a
// question tested all its triangles (50 µs instead of a tenth of one).
func TestDenseGroundWithAFarTriangleKeepsItsCellsSmall(test *testing.T) {
	mesh := bumpyGround(60)
	const far = 100000
	first := uint32(mesh.VertexCount())
	mesh.Positions = append(mesh.Positions, far, 0, far, far+1, 0, far, far, 0, far+1)
	mesh.Indices = append(mesh.Indices, first, first+1, first+2)
	world := New()
	world.Nodes = []*Node{{Mesh: mesh}}
	if _, found := world.GroundHeight(far+0.25, far+0.25); !found {
		test.Fatal("the far triangle is not found")
	}
	index := world.ground
	for cell := range index.cellKeys {
		if held := index.cellStarts[cell+1] - index.cellStarts[cell]; held > mostTrianglesACell {
			test.Fatalf("a cell holds %d of the %d triangles", held, len(index.triangles))
		}
	}
	if len(index.large) > 1 {
		test.Errorf("%d triangles are tested at every question, want only the one across the grid", len(index.large))
	}
}

// A node marked as ground is walkable where it shows its mesh, and another node showing the same
// mesh is not: the mark is the node's, the mesh stays as it is.
func TestANodeMarkedAsGroundIsWalkableAndItsMeshStaysAsItIs(test *testing.T) {
	mesh := slopedSquare()
	mesh.Ground = false
	world := New()
	moved := graphics.Translate(graphics.Vector{100, 0, 0, 1})
	world.Nodes = []*Node{{Mesh: mesh, Ground: true, Transform: graphics.Identity()}, {Mesh: mesh, Transform: moved}}
	if _, found := world.GroundHeight(5, 5); !found {
		test.Error("the node marked as ground is not walkable")
	}
	if height, found := world.GroundHeight(105, 5); found {
		test.Errorf("the unmarked node showing the same mesh is walkable, at %v", height)
	}
}

// squareGrid is a walkable grid of side × side squares, each squareSide wide, at one height.
func squareGrid(side int, squareSide, height float32) *Mesh {
	mesh := &Mesh{Ground: true}
	for row := range side + 1 {
		for column := range side + 1 {
			mesh.Positions = append(mesh.Positions, float32(column)*squareSide, height, float32(row)*squareSide)
		}
	}
	for row := range side {
		for column := range side {
			corner := uint32(row*(side+1) + column)
			below := corner + uint32(side+1)
			mesh.Indices = append(mesh.Indices, corner, corner+1, below+1, corner, below+1, below)
		}
	}
	return mesh
}

// Ground of many small triangles and many large ones (a detailed path across wide fields) sizes
// its cells for the small ones; the large ones get cells of their own size, where every question
// tested every one of them.
func TestManyLargeTrianglesBesideSmallOnesAreIndexedToo(test *testing.T) {
	const pathHeight, fieldHeight = 5, 0
	world := New()
	world.Nodes = []*Node{{Mesh: squareGrid(40, 0.1, pathHeight)}, {Mesh: squareGrid(30, 10, fieldHeight)}}
	if height, found := world.GroundHeight(2, 2); !found || height != pathHeight {
		test.Errorf("the path is at %v (%v), want %v", height, found, pathHeight)
	}
	if height, found := world.GroundHeight(100, 100); !found || height != fieldHeight {
		test.Errorf("the field is at %v (%v), want %v", height, found, fieldHeight)
	}
	if large := len(world.ground.large); large > mostLargeTriangles {
		test.Errorf("every question tests %d large triangles, want at most %d", large, mostLargeTriangles)
	}
}
