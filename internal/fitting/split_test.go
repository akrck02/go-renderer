package fitting

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
)

// shortIndexVertices is how many vertices 16-bit indices can number, keeping 65,535 free for the
// primitive restart of OpenGL ES 3.
const shortIndexVertices = 65535

// grid is a side×side square of vertices as two triangles a cell, in the order a program builds it.
func grid(side int) []uint32 {
	var indices []uint32
	for row := range side - 1 {
		for column := range side - 1 {
			corner := uint32(row*side + column)
			below := corner + uint32(side)
			indices = append(indices, corner, below, corner+1, corner+1, below, below+1)
		}
	}
	return indices
}

// shuffled is the same triangles in a random (seeded) order, as a cache optimiser might leave them.
func shuffled(indices []uint32) []uint32 {
	triangles := make([][3]uint32, len(indices)/3)
	for triangle := range triangles {
		copy(triangles[triangle][:], indices[triangle*3:])
	}
	rand.New(rand.NewPCG(7, 11)).Shuffle(len(triangles), func(first, second int) {
		triangles[first], triangles[second] = triangles[second], triangles[first]
	})
	result := make([]uint32, 0, len(indices))
	for _, triangle := range triangles {
		result = append(result, triangle[:]...)
	}
	return result
}

// drawnTriangles maps every piece's triangles back to the mesh's vertex numbers, in draw order.
func drawnTriangles(pieces []Piece) []uint32 {
	var drawn []uint32
	for _, piece := range pieces {
		for _, index := range piece.Indices {
			drawn = append(drawn, piece.Vertices[index])
		}
	}
	return drawn
}

func sortedTriangles(indices []uint32) [][3]uint32 {
	triangles := make([][3]uint32, len(indices)/3)
	for triangle := range triangles {
		copy(triangles[triangle][:], indices[triangle*3:])
	}
	slices.SortFunc(triangles, func(first, second [3]uint32) int { return slices.Compare(first[:], second[:]) })
	return triangles
}

// uploadedVertices counts the vertices all the pieces upload, those shared counted in each.
func uploadedVertices(pieces []Piece) int {
	count := 0
	for _, piece := range pieces {
		count += len(piece.Vertices)
	}
	return count
}

func checkPieces(test *testing.T, indices []uint32, pieces []Piece, largest int) {
	test.Helper()
	for number, piece := range pieces {
		if len(piece.Vertices) > largest {
			test.Fatalf("piece %d holds %d vertices, more than %d", number, len(piece.Vertices), largest)
		}
	}
	if !slices.Equal(sortedTriangles(drawnTriangles(pieces)), sortedTriangles(indices)) {
		test.Fatal("the pieces do not draw every triangle exactly once")
	}
	if uploaded, bound := uploadedVertices(pieces), len(indices); uploaded > bound {
		test.Fatalf("%d vertices uploaded, more than three a triangle (%d)", uploaded, bound)
	}
}

// ceilDivide rounds up: how many pieces of a size it takes to hold a count, a last part piece
// included. It bounds how many pieces an in-order split may make before it reorders the mesh.
func TestCeilDivideCountsAPartPieceAsAPiece(test *testing.T) {
	for _, each := range []struct{ dividend, divisor, pieces int }{{6, 3, 2}, {7, 3, 3}, {8, 3, 3}, {1, 3, 1}, {0, 3, 0}} {
		if pieces := ceilDivide(each.dividend, each.divisor); pieces != each.pieces {
			test.Errorf("ceilDivide(%d, %d) = %d, want %d", each.dividend, each.divisor, pieces, each.pieces)
		}
	}
}

func TestEveryTriangleLandsInExactlyOnePieceThatFits(test *testing.T) {
	indices := grid(60)
	checkPieces(test, indices, Split(indices, 100, false), 100)
}

func TestAMeshThatComesInOrderKeepsItsOrder(test *testing.T) {
	indices := grid(60)
	if !slices.Equal(drawnTriangles(Split(indices, 100, false)), indices) {
		test.Error("a mesh split well in its own order was reordered")
	}
}

// q's case: a million vertices in shuffled order make 89 pieces and 5.8 million uploaded
// vertices in their own order; ordered by lowest index, about as many as the mesh has.
func TestAShuffledGridIsReorderedToUploadAboutItsOwnVertices(test *testing.T) {
	const side = 400
	indices := shuffled(grid(side))
	pieces := Split(indices, shortIndexVertices, false)
	checkPieces(test, indices, pieces, shortIndexVertices)
	if uploaded, vertices := uploadedVertices(pieces), side*side; uploaded > vertices*11/10 {
		test.Errorf("%d vertices uploaded for a mesh of %d, want within a tenth", uploaded, vertices)
	}
}

// A translucent mesh blends in the order its triangles are drawn, so its order is never changed.
func TestATranslucentMeshKeepsItsOrderEvenWhenShuffled(test *testing.T) {
	indices := shuffled(grid(400))
	pieces := Split(indices, shortIndexVertices, true)
	checkPieces(test, indices, pieces, shortIndexVertices)
	if !slices.Equal(drawnTriangles(pieces), indices) {
		test.Error("a mesh told to keep its order was drawn in another")
	}
}

func TestATriangleThatRepeatsAVertexTakesItOnce(test *testing.T) {
	indices := []uint32{0, 1, 0, 2, 2, 1} // three vertices in all, each triangle repeating one
	pieces := Split(indices, 3, false)
	checkPieces(test, indices, pieces, 3)
	if len(pieces) != 1 {
		test.Errorf("got %d pieces, want 1: the three vertices fit in one", len(pieces))
	}
}

func TestNoTrianglesMakeNoPieces(test *testing.T) {
	if pieces := Split(nil, shortIndexVertices, false); len(pieces) != 0 {
		test.Errorf("got %d pieces from no triangles", len(pieces))
	}
}

func benchmarkSplit(b *testing.B, indices []uint32) {
	b.ResetTimer()
	for b.Loop() {
		Split(indices, shortIndexVertices, false)
	}
}

// The numbers in "When the device is small": a million-vertex mesh splits in about 23 ms in
// order, and up to about 185 ms shuffled.
func BenchmarkSplitAMillionVerticesInOrder(b *testing.B) { benchmarkSplit(b, grid(1000)) }
func BenchmarkSplitAMillionVerticesShuffled(b *testing.B) {
	benchmarkSplit(b, shuffled(grid(1000)))
}

// A piece uploads only its own vertices' data, in the order its indices number them: here three
// values a vertex, the vertices 4, 0 and 2.
func TestGatherCopiesAPiecesVerticesInItsOrder(test *testing.T) {
	values := []float32{0, 0, 0, 1, 1, 1, 2, 2, 2, 3, 3, 3, 4, 4, 4}
	got := Gather(values, 3, []uint32{4, 0, 2})
	if want := []float32{4, 4, 4, 0, 0, 0, 2, 2, 2}; !slices.Equal(got, want) {
		test.Fatalf("gathered %v, want %v", got, want)
	}
}

// A mesh numbering many more vertices than it uses (a coarse detail level sharing a large mesh's
// vertices, or a stray index) splits as a dense one does, every triangle once, each piece fitting,
// and the pieces name the mesh's own vertices: its lookup is made for the vertices it uses, not
// one entry for every number up to the largest.
func TestAMeshThatUsesFewOfItsVerticesSplitsAsADenseOneDoes(test *testing.T) {
	dense := grid(60)
	spread := make([]uint32, len(dense))
	for position, index := range dense {
		spread[position] = index * 1000 // far apart: 3.6 million numbered for 3,600 used
	}
	for _, keepOrder := range []bool{true, false} {
		pieces := Split(spread, 100, keepOrder)
		checkPieces(test, spread, pieces, 100)
		if want := Split(dense, 100, keepOrder); len(pieces) != len(want) {
			test.Errorf("keepOrder %v: %d pieces, where the dense mesh makes %d", keepOrder, len(pieces), len(want))
		}
	}
}

// A vertex past the values (a stray index in the mesh) is gathered as zeros, a corner at the
// origin, where reading it panicked.
func TestGatherGivesZerosForAVertexPastTheValues(test *testing.T) {
	values := []float32{1, 1, 1, 2, 2, 2}
	got := Gather(values, 3, []uint32{1, 1 << 31, 0})
	if want := []float32{2, 2, 2, 0, 0, 0, 1, 1, 1}; !slices.Equal(got, want) {
		test.Fatalf("gathered %v, want %v", got, want)
	}
}

// Split numbers each piece's vertices with 16-bit indices. A largest piece above 65,536 vertices
// cannot be numbered so, yet Split accepts it and its indices wrap around: 90,000 vertices in one
// piece draw a quarter of their triangles with the wrong corners.
func TestAPieceIsNeverLargerThan16BitIndicesCanNumber(test *testing.T) {
	indices := grid(300) // 90,000 vertices
	pieces := Split(indices, 100000, false)
	if !slices.Equal(drawnTriangles(pieces), indices) {
		test.Error("a piece of more than 65,536 vertices draws other triangles than the mesh's")
	}
}

// A largest piece under a triangle's three vertices is taken as three: every piece still holds a
// whole triangle and every triangle is drawn.
func TestAPieceLimitUnderThreeStillDrawsEveryTriangle(test *testing.T) {
	indices := grid(6)
	for _, largest := range []int{-1, 0, 2} {
		checkPieces(test, indices, Split(indices, largest, false), 3)
	}
}

// Indices that do not make a whole triangle at the end are left out, and a list shorter than a
// triangle makes no piece: neither fails.
func TestIndicesLeftOverAfterTheLastTriangleAreLeftOut(test *testing.T) {
	indices := grid(10)
	pieces := Split(append(slices.Clone(indices), 7, 3000), 10, false)
	if !slices.Equal(sortedTriangles(drawnTriangles(pieces)), sortedTriangles(indices)) {
		test.Error("the whole triangles were not drawn exactly once with two indices left over")
	}
	for _, short := range [][]uint32{{4}, {4, 9}} {
		if pieces := Split(short, shortIndexVertices, false); len(pieces) != 0 {
			test.Errorf("%v made %d pieces, want none", short, len(pieces))
		}
	}
}

// farIndex is an index past what a 32-bit int holds: int(farIndex) is negative there.
const farIndex = 1 << 31

// Split numbers vertices by the largest index plus one. On 32 bits an index of 2^31 or more is a
// negative int, the lookup cannot be made, and Split panics: a backend that splits meshes on such
// a device (gles without 32-bit indices, the 3DS) stops the program on one stray index.
func TestAStrayIndexPast32BitsDoesNotStopSplit(test *testing.T) {
	if strconv.IntSize != 32 {
		test.Skip("int(2^31) is negative only where int has 32 bits (GOARCH=386); on 64 bits the lookup is 8 GiB")
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("Split panicked: %v", recovered)
		}
	}()
	Split([]uint32{0, 1, 2, 2, 1, farIndex}, 4, true)
}
