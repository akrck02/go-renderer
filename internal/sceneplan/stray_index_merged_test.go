package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 140: a stray index in a mesh whose instances are merged into one.

// apartMetres is how far apart the test's two instances stand.
const apartMetres = 100

// A mesh a program builds can hold an index past its positions; the ground leaves that triangle
// out and Split gives it a corner at the origin. Merged with its instances into one mesh, the
// stray index must not name the next instance's vertex: the triangle would stretch from one copy
// to the other, a sliver across the scene, and the last copy's would name no vertex at all.
func TestAStrayIndexDoesNotJoinTwoMergedInstances(test *testing.T) {
	test.Skip("hunter: MergeInstances offsets a stray index into the next instance's vertices, drawing a triangle from one copy to the other (and past the last) (severity 2, pre-existing)")
	mesh := &scene.Mesh{
		Positions: []float32{0, 0, 0, 1, 0, 0, 0, 0, 1, 1, 0, 1},
		Normals:   []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0},
		Indices:   []uint32{0, 2, 1, 1, 2, 4}, // the second triangle's last corner names no vertex
	}
	here, there := graphics.Identity(), graphics.Identity()
	there[12] = apartMetres // moved along x (the matrix is column by column)
	instances := &scene.Instances{Transforms: []graphics.Matrix{here, there}}
	merged := &scene.Mesh{}
	MergeInstances(merged, mesh, PackInstances(instances), len(instances.Transforms))
	vertices, total := uint32(mesh.VertexCount()), uint32(merged.VertexCount())
	for start := 0; start+2 < len(merged.Indices); start += 3 {
		corners := merged.Indices[start : start+3]
		for _, corner := range corners {
			if corner >= total {
				test.Fatalf("merged triangle %v names vertex %d of %d", corners, corner, total)
			}
			if corner/vertices != corners[0]/vertices {
				test.Fatalf("merged triangle %v joins two instances %d metres apart", corners, apartMetres)
			}
		}
	}
}
