package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 138: a mesh without normals whose index names no vertex.

// A mesh a program builds can hold an index past its positions: the walkable ground leaves that
// triangle out (d26c153) and Split and Gather give it a corner at the origin (33daa63). Drawn
// without normals, its normals are computed first, and that must not panic the frame either: the
// triangles whose corners exist still get theirs.
func TestAMeshWithAStrayIndexAndNoNormalsIsPacked(test *testing.T) {
	test.Skip("hunter: a mesh without normals and with an index past its positions panics InterleaveVertices (ComputeNormals) on its first draw (severity 3, pre-existing)")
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
