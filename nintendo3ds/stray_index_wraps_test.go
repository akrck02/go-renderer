package nintendo3ds

import "testing"

// Hunter q, round 142: a stray index in a mesh small enough for one piece on the 3DS.

// strayIndex is past a 16-bit index's reach: cut to 16 bits it is 1, a vertex the mesh has.
const strayIndex = 1<<16 + 1

// A mesh a program builds can hold an index past its positions: Split and Gather give that corner
// the origin (33daa63) and the ground leaves its triangle out. A mesh small enough for one piece
// has its indices cut to 16 bits instead, and a stray 65,537 becomes vertex 1: the triangle is
// drawn to a corner of the mesh it never named. Its corner must not land on another vertex.
func TestAStrayIndexIsNotCutToAVertexTheMeshHas(test *testing.T) {
	test.Skip("hunter: splitForShortIndices cuts a small mesh's stray index to 16 bits, so 65,537 draws to vertex 1 (severity 2, pre-existing)")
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
