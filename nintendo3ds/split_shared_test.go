package nintendo3ds

import "testing"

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
