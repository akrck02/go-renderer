package scene

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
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

// The cells start at the ground's lowest x and z, wherever its first triangle lies: a triangle
// before the cells' corner could not be numbered, and every question would test it one by one.
func TestTheGroundsCellsStartAtItsLowestCorner(test *testing.T) {
	index := buildGroundIndex([]groundTriangle{
		{{0, 0, 0, 1}, {1, 0, 0, 1}, {0, 0, 1, 1}},
		{{-5, 0, -7, 1}, {-4, 0, -7, 1}, {-5, 0, -6, 1}},
	})
	if index.originX != -5 || index.originZ != -7 || len(index.large) != 0 {
		test.Errorf("the cells start at (%g, %g), with %d triangles tested one by one; want (-5, -7) and none",
			index.originX, index.originZ, len(index.large))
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

// A program that builds its ground (a terrain from noise, a height divided by a distance of zero)
// can make a corner no surface has (not a number, infinite); the rest of its ground must still be
// found.

// goodGround is a walkable triangle at height 1 over the square from (0, 0) to (10, 10).
func goodGround() *Node {
	return &Node{Mesh: &Mesh{Ground: true, Positions: []float32{0, 1, 0, 10, 1, 0, 0, 1, 10}}}
}

// groundHeightBeside asks the height at (1, 1) of a scene with the good ground and a walkable
// mesh, and tells what it panicked with, if it did.
func groundHeightBeside(mesh *Mesh) (height float32, found bool, panicked string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			panicked = fmt.Sprint(recovered)
		}
	}()
	mesh.Ground = true
	world := New()
	world.Nodes = []*Node{{Mesh: mesh}, goodGround()}
	height, found = world.GroundHeight(1, 1)
	return height, found, ""
}

// leftOutMeshes are walkable meshes whose triangles no surface has: a corner that is not a number
// or infinite, heights that are not numbers or infinite, or an index past the mesh's positions (a
// mesh a program built, or one a loader let through).
func leftOutMeshes() map[string]*Mesh {
	notANumber, infinity := float32(math.NaN()), float32(math.Inf(1))
	return map[string]*Mesh{
		"a corner not a number":      {Positions: []float32{notANumber, 5, 0, 10, 5, 0, 0, 5, 10}},
		"no corner a number":         {Positions: []float32{notANumber, 5, notANumber, notANumber, 5, notANumber, notANumber, 5, notANumber}},
		"heights not a number":       {Positions: []float32{0, notANumber, 0, 10, notANumber, 0, 0, notANumber, 10}},
		"an infinite corner":         {Positions: []float32{infinity, 5, 0, 10, 5, 0, 0, 5, 10}},
		"an infinite height":         {Positions: []float32{0, infinity, 0, 10, 5, 0, 0, 5, 10}},
		"an index past the vertices": {Positions: []float32{0, 5, 0, 10, 5, 0, 0, 5, 10}, Indices: []uint32{0, 1, 7}},
	}
}

// The triangles of those meshes are left out, and an empty mesh or a triangle of one point adds
// nothing: asking for the ground does not panic, and the good ground beside them is found as it
// would be alone.
func TestOddMeshesBesideTheGroundDoNotHideIt(test *testing.T) {
	odd := leftOutMeshes()
	odd["empty"] = &Mesh{}
	odd["one point"] = &Mesh{Positions: []float32{1, 5, 1, 1, 5, 1, 1, 5, 1}}
	for name, mesh := range odd {
		height, found, panicked := groundHeightBeside(mesh)
		if panicked != "" || !found || height != 1 {
			test.Errorf("beside a mesh with %s the ground is at %v (found: %v, panicked: %q), want 1", name, height, found, panicked)
		}
	}
}

// The ground's range of heights (GroundHeights), which a camera uses to frame the scene, is the
// good ground's alone beside a mesh whose triangles are left out: one corner that is not a number
// or infinite would make the range not a number, or endless.
func TestMeshesLeftOutOfTheGroundLeaveItsHeightsAsTheyAre(test *testing.T) {
	for name, mesh := range leftOutMeshes() {
		mesh.Ground = true
		world := New()
		world.Nodes = []*Node{{Mesh: mesh}, goodGround()}
		if lowest, highest, found := world.GroundHeights(); !found || lowest != 1 || highest != 1 {
			test.Errorf("beside a mesh with %s the ground's heights are %v to %v (found: %v), want 1 to 1", name, lowest, highest, found)
		}
	}
}

// The ground's cells are sized by the median triangle, and a triangle covering more than
// mostCellsATriangle cells is put aside, its cells counted as an int. On a 32-bit target (the 3DS
// through TinyGo, GOARCH=386 here) an int holds up to 2^31 - 1: run with GOARCH=386 to see it.

// islandOverSeaFloor is two walkable triangles a metre wide by the corner, over a sea floor of one
// triangle 65,536 by 32,769 metres: the floor covers 65,537 × 32,770 cells of a metre, more than
// a 32-bit int counts.
func islandOverSeaFloor() *Scene {
	island := &Mesh{Ground: true, Positions: []float32{0, 1, 0, 1, 1, 0, 0, 1, 1, 1, 1, 1, 2, 1, 1, 1, 1, 2},
		Indices: []uint32{0, 2, 1, 3, 5, 4}}
	floor := &Mesh{Ground: true, Positions: []float32{0, -5, 0, 65536, -5, 0, 0, -5, 32769}, Indices: []uint32{0, 2, 1}}
	world := New()
	world.Nodes = []*Node{{Transform: graphics.Identity(), Mesh: island}, {Transform: graphics.Identity(), Mesh: floor}}
	return world
}

// A sea floor wide in cells under a small island is ground, on 32 bits as on 64: its cells
// counted past an int's range wrapped to a number below zero, which passed for "few cells", and
// making the list of them panicked (makeslice: cap out of range).
func TestASeaFloorOfManyCellsIsGroundOn32Bits(test *testing.T) {
	world := islandOverSeaFloor()
	if height, found := world.GroundHeight(30000, 10000); !found || height != -5 {
		test.Errorf("the sea floor is at %v, %v, want -5", height, found)
	}
}

// The ground keeps only the cells that hold triangles, found by a key of column and row, sorted a
// byte of the key at a time.

// steppingStones are small walkable triangles, one a metre wide at each place, each at its own
// height, all below zero on both axes.
func steppingStones(places [][2]float32) *Scene {
	mesh := &Mesh{Ground: true}
	for number, place := range places {
		x, z, height := place[0], place[1], float32(number)
		first := uint32(len(mesh.Positions) / 3)
		mesh.Positions = append(mesh.Positions, x, height, z, x+1, height, z, x, height, z+1)
		mesh.Indices = append(mesh.Indices, first, first+2, first+1)
	}
	world := New()
	world.Nodes = []*Node{{Transform: graphics.Identity(), Mesh: mesh}}
	return world
}

// Stones spread over more than 256 columns and rows (so the keys differ in more than their lowest
// byte), on both diagonals and below zero, are each found at their own height, and the water
// between them is not ground.
func TestStonesAcrossManyCellsAreEachFoundAtTheirHeight(test *testing.T) {
	var places [][2]float32
	for step := range 300 {
		places = append(places, [2]float32{float32(-1000 + 3*step), float32(-1000 + 3*step)})
		places = append(places, [2]float32{float32(-1000 + 3*step), float32(-1000 + 3*(299-step))})
	}
	world := steppingStones(places)
	for number, place := range places {
		height, found := world.GroundHeight(place[0]+0.25, place[1]+0.25)
		if !found || height != float32(number) {
			test.Fatalf("stone %d at %v is at %v, %v", number, place, height, found)
		}
	}
	if _, found := world.GroundHeight(-1000+1.5, -1000+1.5); found {
		test.Error("the water between two stones is ground")
	}
}

// The ground index's allocation test counts every allocation the process makes while the index
// is built, the runtime's own included. Run on its own, the build sets off the process's first
// collections, whose start allocates too, and the test fails with 11 allocations; run after the
// rest of the package has warmed the runtime, it passes. Its outcome depends on which tests ran
// before it, so `go test -run TestBuildingTheGroundIndex ./scene` fails on a clean checkout.
func TestTheGroundAllocationTestPassesOnItsOwn(test *testing.T) {
	if runtime.GOOS == "js" {
		test.Skip("a browser starts no process")
	}
	program, err := os.Executable()
	if err != nil {
		test.Fatal(err)
	}
	alone := exec.Command(program, "-test.run=^TestBuildingTheGroundIndexTakesAFewAllocations$", "-test.count=1")
	if output, err := alone.CombinedOutput(); err != nil {
		test.Errorf("run on its own, the ground index's allocation test fails: %v\n%s", err, output)
	}
}
