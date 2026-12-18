package fitting

import "slices"

// verticesPerTriangle is how many indices make one triangle.
const verticesPerTriangle = 3

// reorderPastPiecesPerNeeded is how many times more pieces than the fewest possible the
// program's own order may make before Split tries another: a mesh whose triangles come in no
// useful order (a shuffled grid makes 89 pieces where 16 would do) repeats most of its vertices
// in several pieces. The rule is q's, from the device-limits plan.
const reorderPastPiecesPerNeeded = 2

// mostShortIndexVertices is how many vertices 16-bit indices can number: a larger piece would
// wrap its indices around and draw the wrong corners.
const mostShortIndexVertices = 1 << 16

// unlimited lets splitInOrder make as many pieces as the triangles need.
const unlimited = -1

// unseen marks, in the lookup, a vertex the current piece does not hold yet.
const unseen = -1

// Piece is part of a mesh whose vertices are few enough for its indices to number them.
type Piece struct {
	// Vertices are the numbers, in the whole mesh, of the vertices the piece uses, in the order
	// its indices count them.
	Vertices []uint32
	// Indices are the piece's triangles, three to a triangle, numbering Vertices.
	Indices []uint16
}

// Split cuts a mesh's triangles (indices, three to a triangle) into pieces of at most
// largestPieceVertices vertices each, and never more than 16-bit indices can number, so each piece
// can be drawn with 16-bit indices. Every triangle lands in exactly one piece. Split keeps the mesh's own order of triangles, unless that
// order repeats so many vertices across pieces that ordering the triangles by their lowest index
// uploads fewer, and keepOrder is false. A translucent material needs keepOrder: the order its
// triangles are drawn in changes how they blend.
func Split(indices []uint32, largestPieceVertices int, keepOrder bool) []Piece {
	largestPieceVertices = min(max(largestPieceVertices, verticesPerTriangle), mostShortIndexVertices)
	vertexCount := 0
	if len(indices) > 0 {
		numbered := int64(slices.Max(indices)) + 1 // in 64 bits: an index of 2^31 is below zero in a 32-bit int
		if numbered > int64(len(indices)) {
			return splitSparse(indices, largestPieceVertices, keepOrder)
		}
		vertexCount = int(numbered)
	}
	lookup := slices.Repeat([]int32{unseen}, vertexCount)
	mostPieces := unlimited
	if !keepOrder {
		mostPieces = reorderPastPiecesPerNeeded * ceilDivide(vertexCount, largestPieceVertices)
	}
	pieces, complete := splitInOrder(indices, nil, lookup, largestPieceVertices, mostPieces)
	if complete {
		return pieces
	}
	pieces, _ = splitInOrder(indices, orderByLowestIndex(indices, vertexCount), lookup, largestPieceVertices, unlimited)
	return pieces
}

// splitSparse splits a mesh that numbers more vertices than it has indices (a stray index far
// past the others, or a coarse detail level of a large mesh), whose lookup, one entry a vertex up
// to the largest, would be mostly empty: 8 GiB for an index of 2^31, and on 32 bits a size below
// zero, which panicked. It numbers the vertices the indices use from 0, in their order, splits
// those, and gives the pieces their own numbers back.
func splitSparse(indices []uint32, largestPieceVertices int, keepOrder bool) []Piece {
	used := slices.Compact(slices.Sorted(slices.Values(indices)))
	renumbered := make([]uint32, len(indices))
	for position, index := range indices {
		number, _ := slices.BinarySearch(used, index)
		renumbered[position] = uint32(number)
	}
	pieces := Split(renumbered, largestPieceVertices, keepOrder) // dense now: as many vertices as indices at most
	for _, piece := range pieces {
		for position, vertex := range piece.Vertices {
			piece.Vertices[position] = used[vertex]
		}
	}
	return pieces
}

func ceilDivide(dividend, divisor int) int { return (dividend + divisor - 1) / divisor }

// splitInOrder fills pieces one triangle at a time, in order (the triangles' numbers, or nil for
// the mesh's own order), starting a new piece when a triangle's new vertices would not fit. It
// gives up, answering false, as soon as it needs more than mostPieces (unless unlimited): the
// rest of a bad order is not worth splitting. One lookup for the whole mesh says where the current
// piece holds each vertex; it is left all unseen again on return.
func splitInOrder(indices []uint32, order []int32, lookup []int32, largestPieceVertices, mostPieces int) ([]Piece, bool) {
	var pieces []Piece
	current := newPiece(min(largestPieceVertices, len(lookup)))
	for position := range len(indices) / verticesPerTriangle {
		triangle := position
		if order != nil {
			triangle = int(order[position])
		}
		corners := indices[triangle*verticesPerTriangle : (triangle+1)*verticesPerTriangle]
		if len(current.Vertices)+newVertices(corners, lookup) > largestPieceVertices {
			forget(lookup, current.Vertices)
			pieces = append(pieces, current)
			if len(pieces) == mostPieces {
				return nil, false
			}
			current = newPiece(largestPieceVertices)
		}
		current.add(corners, lookup)
	}
	forget(lookup, current.Vertices)
	if len(current.Indices) > 0 {
		pieces = append(pieces, current)
	}
	return pieces, true
}

// trianglesPerVertex is about how many triangles share each vertex of a closed mesh; a piece's
// indices are made room for at that rate, so they rarely grow.
const trianglesPerVertex = 2

// newPiece makes an empty piece with room for its vertices and their triangles.
func newPiece(vertices int) Piece {
	return Piece{
		Vertices: make([]uint32, 0, vertices),
		Indices:  make([]uint16, 0, vertices*trianglesPerVertex*verticesPerTriangle),
	}
}

// newVertices counts the corners the current piece does not hold yet, each once.
func newVertices(corners []uint32, lookup []int32) int {
	count := 0
	for position, corner := range corners {
		if lookup[corner] == unseen && !slices.Contains(corners[:position], corner) {
			count++
		}
	}
	return count
}

// add puts a triangle into the piece, taking in the vertices it does not hold yet.
func (piece *Piece) add(corners []uint32, lookup []int32) {
	for _, corner := range corners {
		if lookup[corner] == unseen {
			lookup[corner] = int32(len(piece.Vertices))
			piece.Vertices = append(piece.Vertices, corner)
		}
		piece.Indices = append(piece.Indices, uint16(lookup[corner]))
	}
}

// forget marks a finished piece's vertices unseen, so the lookup serves the next piece without
// being cleared whole.
func forget(lookup []int32, vertices []uint32) {
	for _, vertex := range vertices {
		lookup[vertex] = unseen
	}
}

// orderByLowestIndex lists the triangles' numbers by their lowest vertex, with a counting pass:
// triangles that share vertices of a cache-friendly mesh end up near each other again, whatever
// order they came in.
func orderByLowestIndex(indices []uint32, vertexCount int) []int32 {
	triangleCount := len(indices) / verticesPerTriangle
	starts := make([]int32, vertexCount+1)
	for triangle := range triangleCount {
		starts[lowestCorner(indices, triangle)+1]++
	}
	for vertex := 1; vertex <= vertexCount; vertex++ {
		starts[vertex] += starts[vertex-1]
	}
	order := make([]int32, triangleCount)
	for triangle := range triangleCount {
		lowest := lowestCorner(indices, triangle)
		order[starts[lowest]] = int32(triangle)
		starts[lowest]++
	}
	return order
}

func lowestCorner(indices []uint32, triangle int) uint32 {
	first := triangle * verticesPerTriangle
	return min(indices[first], indices[first+1], indices[first+2])
}

// Gather copies the values of a piece's vertices (Piece.Vertices), perVertex values each, in the
// order given: the vertex data a backend uploads with the piece's indices. A vertex past the
// values (a stray index in the mesh) gets zeros, a corner at the origin, where reading it panicked.
func Gather(values []float32, perVertex int, vertices []uint32) []float32 {
	gathered := make([]float32, len(vertices)*perVertex)
	vertexCount := uint64(len(values) / max(perVertex, 1))
	for position, vertex := range vertices {
		if uint64(vertex) >= vertexCount {
			continue // left as zeros
		}
		start := int(vertex) * perVertex
		copy(gathered[position*perVertex:], values[start:start+perVertex])
	}
	return gathered
}
