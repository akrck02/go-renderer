package gles

import (
	"testing"

	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Mesh.GPU is the backends' to write ("backend handle"), but it is an exported field of a struct a
// program may copy: a variant made from a mesh already drawn (variant := *mesh, a new shape or
// material) carries the original's handles and version. The renderer then finds buffers for the
// variant that hold the original's shape and uploads nothing, so the variant is drawn as the
// original. A mesh the renderer has never drawn is uploaded, whatever it was copied from.
func TestAVariantCopiedFromADrawnMeshIsUploadedWithItsOwnShape(test *testing.T) {
	test.Skip("hunter: a copied Mesh keeps the original's GPU handles and version, so its own shape is never uploaded (round 200)")
	fake := newRecorder()
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world, lens := markedFloor()
	renderer.Draw(world, lens, 640, 480)
	variant := *world.Nodes[0].Mesh
	variant.Positions = []float32{-5, 0, -5, -5, 0, 5, 5, 0, 5}
	variant.Indices = []uint32{0, 1, 2}
	world.Nodes = append(world.Nodes, &scene.Node{Name: "variant", Mesh: &variant})
	fake.forget()
	renderer.Draw(world, lens, 640, 480)
	if uploads := fake.bufferUploads[ElementArrayBuffer]; uploads != 1 {
		test.Errorf("index uploads = %d on the frame the variant first appears, want its own once", uploads)
	}
}
