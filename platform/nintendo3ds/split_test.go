package nintendo3ds

import (
	"slices"
	"testing"
)

// A terrain shares each vertex among up to six triangles; cut into pieces, every triangle must
// still read its own three vertices, each piece copying the ones it needs.
func TestASharedVertexGridIsCutWithEveryTriangleReadingItsOwnCorners(test *testing.T) {
	const side = 300 // 90 000 vertices, more than 16-bit indices reach
	vertices := make([]float32, side*side)
	for index := range vertices {
		vertices[index] = float32(index) // one float per vertex: its own number
	}
	var indices []uint32
	for row := range side - 1 {
		for column := range side - 1 {
			corner := uint32(row*side + column)
			indices = append(indices, corner, corner+side, corner+1, corner+1, corner+side, corner+side+1)
		}
	}
	drawn := 0
	for _, piece := range splitForShortIndices(vertices, indices, 1, nil) {
		if len(piece.vertices) > largestPieceVertices {
			test.Fatalf("a piece has %d vertices", len(piece.vertices))
		}
		for position, local := range piece.indices {
			if want := float32(indices[drawn+position]); piece.vertices[local] != want {
				test.Fatalf("corner %d reads vertex %v, want %v", drawn+position, piece.vertices[local], want)
			}
		}
		drawn += len(piece.indices)
	}
	if drawn != len(indices) {
		test.Fatalf("drew %d corners, want %d", drawn, len(indices))
	}
}

// A small mesh stays in one piece, its triangles named as its indices name them: wound the other
// way round, a triangle would face away and not be drawn.
func TestASmallMeshStaysInOnePiece(test *testing.T) {
	vertices := make([]float32, 3*2)
	pieces := splitForShortIndices(vertices, []uint32{2, 1, 0}, 2, nil)
	if len(pieces) != 1 || !slices.Equal(pieces[0].indices, []uint16{2, 1, 0}) {
		test.Fatalf("pieces %v, want one with the indices 2, 1, 0", pieces)
	}
}

func TestALargeMeshIsCutIntoPiecesOfShortIndices(test *testing.T) {
	// 30 000 separate triangles: 90 000 vertices, more than 16-bit indices reach.
	const triangles = 30000
	vertices := make([]float32, triangles*3)
	indices := make([]uint32, triangles*3)
	for index := range indices {
		vertices[index] = float32(index) // one float per vertex: its own number
		indices[index] = uint32(index)
	}
	pieces := splitForShortIndices(vertices, indices, 1, nil)
	if len(pieces) != 2 {
		test.Fatalf("%d pieces, want 2", len(pieces))
	}
	drawn := 0
	for _, piece := range pieces {
		if len(piece.vertices) > largestPieceVertices {
			test.Fatalf("a piece has %d vertices", len(piece.vertices))
		}
		for position, local := range piece.indices {
			if want := float32(drawn + position); piece.vertices[local] != want {
				test.Fatalf("index %d reads vertex %v, want %v", position, piece.vertices[local], want)
			}
		}
		drawn += len(piece.indices)
	}
	if drawn != triangles*3 {
		test.Fatalf("drew %d corners, want %d", drawn, triangles*3)
	}
}

func TestAMeshWithoutIndicesIsAListOfTriangles(test *testing.T) {
	pieces := splitForShortIndices(make([]float32, 6), nil, 1, nil)
	if len(pieces) != 1 || len(pieces[0].indices) != 6 || pieces[0].indices[5] != 5 {
		test.Fatalf("pieces %v", pieces)
	}
}

// strayIndex is past a 16-bit index's reach: cut to 16 bits it is 1, a vertex the mesh has.
const strayIndex = 1<<16 + 1

// A mesh a program builds can hold an index past its positions: Split and Gather give that corner
// the origin (33daa63) and the ground leaves its triangle out. A mesh small enough for one piece
// has its indices cut to 16 bits instead, and a stray 65,537 becomes vertex 1: the triangle is
// drawn to a corner of the mesh it never named. Its corner must not land on another vertex.
func TestAStrayIndexIsNotCutToAVertexTheMeshHas(test *testing.T) {
	const floatsPerVertex = 3
	vertices := []float32{0, 0, 0, 1, 0, 0, 0, 0, 1}
	pieces := splitForShortIndices(vertices, []uint32{0, 2, strayIndex}, floatsPerVertex, nil)
	for _, piece := range pieces {
		for position := 2; position < len(piece.indices); position += 3 {
			corner := int(piece.indices[position]) * floatsPerVertex
			if corner+floatsPerVertex <= len(piece.vertices) && piece.vertices[corner] == 1 {
				test.Fatalf("the stray corner %d is drawn at vertex %d, (%v)", strayIndex, piece.indices[position],
					piece.vertices[corner:corner+floatsPerVertex])
			}
		}
	}
}
