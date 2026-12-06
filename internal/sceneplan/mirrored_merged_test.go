package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// windingAgreesWithNormal tells whether a merged triangle, wound counter-clockwise, faces the way
// its first corner's normal points.
func windingAgreesWithNormal(merged *scene.Mesh, corners [3]uint32) bool {
	first, second, third := merged.Vertex(corners[0]), merged.Vertex(corners[1]), merged.Vertex(corners[2])
	along := graphics.Vector{second[0] - first[0], second[1] - first[1], second[2] - first[2], 0}
	across := graphics.Vector{third[0] - first[0], third[1] - first[1], third[2] - first[2], 0}
	facing := along.Cross(across)
	normal := merged.Normals[3*corners[0] : 3*corners[0]+3]
	return facing[0]*normal[0]+facing[1]*normal[1]+facing[2]*normal[2] > 0
}

// Merged copies are drawn with the node's matrix, which does not know a copy was mirrored, and
// the shaders turn a normal round on a triangle seen from its back: a mirrored copy's triangles
// must stay wound the way their normals face, or it is lit from behind on gles. With indices or
// without.
func TestAMirroredMergedCopyKeepsItsFrontToItsNormal(test *testing.T) {
	floor := func(indexed bool) *scene.Mesh {
		mesh := &scene.Mesh{Positions: []float32{0, 0, 0, 0, 0, 1, 1, 0, 0}, Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0}}
		if indexed {
			mesh.Indices = []uint32{0, 1, 2}
		}
		return mesh
	}
	packed := make([]float32, 2*FloatsPerInstance)
	plain, mirrored := graphics.Identity(), graphics.Scale(graphics.Vector{-1, 1, 1, 1})
	copy(packed[0:16], plain[:])
	copy(packed[FloatsPerInstance:FloatsPerInstance+16], mirrored[:])
	for _, indexed := range []bool{true, false} {
		merged := &scene.Mesh{}
		MergeInstances(merged, floor(indexed), packed, 2)
		if len(merged.Indices) != 6 {
			test.Fatalf("indexed %v: %d merged indices, want 6", indexed, len(merged.Indices))
		}
		for triangle := range 2 {
			if !windingAgreesWithNormal(merged, [3]uint32(merged.Indices[3*triangle:3*triangle+3])) {
				test.Errorf("indexed %v: copy %d faces away from its normal", indexed, triangle)
			}
		}
	}
}

// The shaders turn a normal round on a face seen from behind for its model's handedness, and
// NormalMatrix keeps the normals' side by the same reading: the two must agree for a mirror
// flattened to nothing along an axis, whose determinant is 0, as they do for a plain mirror.
func TestHandednessReadsAFlattenedMirrorAsNormalMatrixDoes(test *testing.T) {
	for name, want := range map[graphics.Vector]float32{
		{1, 1, 1, 1}: 1, {-1, 1, 1, 1}: -1, {1, 0, 1, 1}: 1, {-1, 0, 1, 1}: -1,
	} {
		if got := Handedness(graphics.Scale(name)); got != want {
			test.Errorf("a scale of %v has handedness %v, want %v", name, got, want)
		}
	}
}
