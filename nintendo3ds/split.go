package nintendo3ds

import "github.com/akrck02/go-renderer/internal/fitting"

// The PICA200 reads indices of 16 bits at most, so a mesh with more vertices is drawn in pieces.
const largestPieceVertices = 65535

// meshPiece is part of a mesh with its own vertices (interleaved, floatsPerVertex each) and the
// triangles that use them, numbered from 0.
type meshPiece struct {
	vertices []float32
	indices  []uint16
}

// splitForShortIndices cuts interleaved vertices and their triangles into pieces of at most
// largestPieceVertices vertices each. A mesh with no indices is a list of triangles. A mesh that
// needs no cutting gets its indices in reused's buffer (nil makes a new one).
func splitForShortIndices(vertices []float32, indices []uint32, floatsPerVertex int, reused *[]uint16) []meshPiece {
	vertexCount := len(vertices) / floatsPerVertex
	if len(indices) == 0 && vertexCount <= largestPieceVertices {
		short := sequence(reused, vertexCount)
		return []meshPiece{{vertices: vertices, indices: short}}
	}
	if len(indices) == 0 {
		indices = make([]uint32, vertexCount)
		for index := range indices {
			indices[index] = uint32(index)
		}
	}
	if vertexCount <= largestPieceVertices {
		return []meshPiece{{vertices: vertices, indices: shortIndices(reused, indices)}}
	}
	// The 3DS's draws do not know their material, so a split keeps the mesh's order of triangles,
	// which a translucent one needs.
	shared := fitting.Split(indices, largestPieceVertices, true)
	pieces := make([]meshPiece, len(shared))
	for index, piece := range shared {
		pieces[index] = meshPiece{vertices: gather(vertices, floatsPerVertex, piece.Vertices), indices: piece.Indices}
	}
	return pieces
}

// gather copies the interleaved values of the vertices numbered, in their order.
func gather(values []float32, perVertex int, vertices []uint32) []float32 {
	gathered := make([]float32, 0, len(vertices)*perVertex)
	for _, vertex := range vertices {
		start := int(vertex) * perVertex
		gathered = append(gathered, values[start:start+perVertex]...)
	}
	return gathered
}

func shortIndices(reused *[]uint16, indices []uint32) []uint16 {
	short := reusedIndices(reused, len(indices))
	for position, index := range indices {
		short[position] = uint16(index)
	}
	return short
}

// sequence is the indices 0, 1, 2… of a list of triangles.
func sequence(reused *[]uint16, count int) []uint16 {
	short := reusedIndices(reused, count)
	for position := range short {
		short[position] = uint16(position)
	}
	return short
}

func reusedIndices(reused *[]uint16, count int) []uint16 {
	if reused == nil {
		return make([]uint16, count)
	}
	*reused = grownTo(*reused, count)
	return *reused
}
