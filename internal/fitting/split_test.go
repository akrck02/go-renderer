package fitting

import (
	"math/rand/v2"
	"slices"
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

func checkPieces(t *testing.T, indices []uint32, pieces []Piece, largest int) {
	t.Helper()
	for number, piece := range pieces {
		if len(piece.Vertices) > largest {
			t.Fatalf("piece %d holds %d vertices, more than %d", number, len(piece.Vertices), largest)
		}
	}
	if !slices.Equal(sortedTriangles(drawnTriangles(pieces)), sortedTriangles(indices)) {
		t.Fatal("the pieces do not draw every triangle exactly once")
	}
	if uploaded, bound := uploadedVertices(pieces), len(indices); uploaded > bound {
		t.Fatalf("%d vertices uploaded, more than three a triangle (%d)", uploaded, bound)
	}
}

func TestEveryTriangleLandsInExactlyOnePieceThatFits(t *testing.T) {
	indices := grid(60)
	checkPieces(t, indices, Split(indices, 100, false), 100)
}

func TestAMeshThatComesInOrderKeepsItsOrder(t *testing.T) {
	indices := grid(60)
	if !slices.Equal(drawnTriangles(Split(indices, 100, false)), indices) {
		t.Error("a mesh split well in its own order was reordered")
	}
}

// q's case: a million vertices in shuffled order make 89 pieces and 5.8 million uploaded
// vertices in their own order; ordered by lowest index, about as many as the mesh has.
func TestAShuffledGridIsReorderedToUploadAboutItsOwnVertices(t *testing.T) {
	const side = 400
	indices := shuffled(grid(side))
	pieces := Split(indices, shortIndexVertices, false)
	checkPieces(t, indices, pieces, shortIndexVertices)
	if uploaded, vertices := uploadedVertices(pieces), side*side; uploaded > vertices*11/10 {
		t.Errorf("%d vertices uploaded for a mesh of %d, want within a tenth", uploaded, vertices)
	}
}

// A translucent mesh blends in the order its triangles are drawn, so its order is never changed.
func TestATranslucentMeshKeepsItsOrderEvenWhenShuffled(t *testing.T) {
	indices := shuffled(grid(400))
	pieces := Split(indices, shortIndexVertices, true)
	checkPieces(t, indices, pieces, shortIndexVertices)
	if !slices.Equal(drawnTriangles(pieces), indices) {
		t.Error("a mesh told to keep its order was drawn in another")
	}
}

func TestATriangleThatRepeatsAVertexTakesItOnce(t *testing.T) {
	indices := []uint32{0, 1, 0, 2, 2, 1} // three vertices in all, each triangle repeating one
	pieces := Split(indices, 3, false)
	checkPieces(t, indices, pieces, 3)
	if len(pieces) != 1 {
		t.Errorf("got %d pieces, want 1: the three vertices fit in one", len(pieces))
	}
}

func TestNoTrianglesMakeNoPieces(t *testing.T) {
	if pieces := Split(nil, shortIndexVertices, false); len(pieces) != 0 {
		t.Errorf("got %d pieces from no triangles", len(pieces))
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
func TestAMeshThatUsesFewOfItsVerticesSplitsAsADenseOneDoes(t *testing.T) {
	dense := grid(60)
	spread := make([]uint32, len(dense))
	for position, index := range dense {
		spread[position] = index * 1000 // far apart: 3.6 million numbered for 3,600 used
	}
	for _, keepOrder := range []bool{true, false} {
		pieces := Split(spread, 100, keepOrder)
		checkPieces(t, spread, pieces, 100)
		if want := Split(dense, 100, keepOrder); len(pieces) != len(want) {
			t.Errorf("keepOrder %v: %d pieces, where the dense mesh makes %d", keepOrder, len(pieces), len(want))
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
