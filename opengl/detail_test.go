package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// A batch given another mesh (a level of detail made again, a mesh replaced) gets a new vertex
// array; the old one and its instance buffer must go, or every such change leaks them.
func TestABatchGivenAnotherMeshFreesItsOldVertexArray(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	first, second := triangleMesh(), triangleMesh()
	packed := make([]float32, 20)
	store := instanceBatches{}
	old := store.FillBatch(nil, first, packed).(*instanceBatch)
	if again := store.FillBatch(old, first, packed).(*instanceBatch); again != old {
		test.Fatalf("a batch given the same mesh was made again")
	}
	made := store.FillBatch(old, second, packed).(*instanceBatch)
	if made == old {
		test.Fatalf("a batch given another mesh was kept")
	}
	// a deleted name may be given again at once, to the new batch
	if gl.IsVertexArray(old.vertexArray) && old.vertexArray != made.vertexArray {
		test.Errorf("the old batch's vertex array %d is still alive", old.vertexArray)
	}
	if gl.IsBuffer(old.instanceBuffer) && old.instanceBuffer != made.instanceBuffer {
		test.Errorf("the old batch's instance buffer %d is still alive", old.instanceBuffer)
	}
}

// triangleMesh is one triangle, enough to upload.
func triangleMesh() *scene.Mesh {
	return &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Normals: []float32{0, 0, 1, 0, 0, 1, 0, 0, 1}}
}
