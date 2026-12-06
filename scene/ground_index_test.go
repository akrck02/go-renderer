package scene

import (
	"math/rand/v2"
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
	triangles := collectGroundTriangles(placedGrounds(world))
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
// triangles and cells: the triangles' list, the cells' two lists and the index itself, made once
// each at their size.
const mostGroundAllocations = 8

// A program that first asks for the ground (the viewer's camera, at its first frame) waits for the
// index to be built: it is made of a few lists, not one per cell, which made the sample island
// allocate 17,000 times in its first frame.
func TestBuildingTheGroundIndexTakesAFewAllocations(test *testing.T) {
	world := New()
	world.Nodes = []*Node{{Mesh: bumpyGround(60)}}
	allocations := testing.AllocsPerRun(5, func() {
		world.InvalidateGround()
		world.GroundHeight(1, 1)
	})
	if allocations > mostGroundAllocations {
		test.Errorf("building the index of %d triangles allocated %v times, want at most %d", 2*60*60+1, allocations, mostGroundAllocations)
	}
}

// mostCellsATriangle is the most cells the ground's grid may have for each of its triangles, in
// any shape: about four for ground on a line, a quarter for ground spread over a square.
const mostCellsATriangle = 8

// Walkable ground with no depth at all (an upright wall along a line, marked as ground) has no
// area to share among cells: its grid is still a few cells a triangle, where sizing them by the
// area made them a thousandth of a unit and asked for a trillion.
func TestGroundAlongALineMakesAFewCells(test *testing.T) {
	world := New()
	world.Nodes = []*Node{{Mesh: &Mesh{Ground: true, Positions: []float32{0, 0, 0, 1e9, 0, 0, 0, 10, 0}}}}
	world.GroundHeight(1, 0)
	if cells := world.ground.columns * world.ground.rows; cells > mostCellsATriangle*len(world.ground.triangles) {
		test.Errorf("ground along a line has %d cells for %d triangles", cells, len(world.ground.triangles))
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
