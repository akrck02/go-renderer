package sceneplan

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 138: a mesh without normals whose index names no vertex.

// A mesh a program builds can hold an index past its positions: the walkable ground leaves that
// triangle out (d26c153) and Split and Gather give it a corner at the origin (33daa63). Drawn
// without normals, its normals are computed first, and that must not panic the frame either: the
// triangles whose corners exist still get theirs.
func TestAMeshWithAStrayIndexAndNoNormalsIsPacked(test *testing.T) {
	mesh := &scene.Mesh{
		Positions: []float32{0, 0, 0, 1, 0, 0, 0, 0, 1, 5, 0, 5},
		Indices:   []uint32{0, 2, 1, 1, 2, 9}, // the second triangle's last corner names no vertex
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("packing the mesh panicked: %v", recovered)
		}
	}()
	packed := InterleaveVertices(mesh)
	if len(packed) != mesh.VertexCount()*FloatsPerVertex {
		test.Fatalf("packed %d values, want %d", len(packed), mesh.VertexCount()*FloatsPerVertex)
	}
	if up := packed[4]; up != 1 { // the first vertex's normal, from the triangle whose corners exist
		test.Errorf("the first vertex's normal has y %v, want 1", up)
	}
}

// Merging copies of a mesh with a stray index computes its normals without panicking and leaves
// that triangle out of every copy: moved past the copies before it, its index would name a vertex
// of the next copy, or one past them all.
func TestMergedCopiesOfAMeshWithAStrayIndexLeaveItsTriangleOut(test *testing.T) {
	mesh := &scene.Mesh{
		Positions: []float32{0, 0, 0, 1, 0, 0, 0, 0, 1, 5, 0, 5},
		Indices:   []uint32{0, 2, 1, 1, 2, 9},
	}
	identity := graphics.Identity()
	instance := append(identity[:], 1, 1, 1, 1)
	packed := append(slices.Clone(instance), instance...)
	var merged scene.Mesh
	MergeInstances(&merged, mesh, packed, 2)
	if want := []uint32{0, 2, 1, 4, 6, 5}; !slices.Equal(merged.Indices, want) {
		test.Errorf("merged indices %v, want %v", merged.Indices, want)
	}
}
