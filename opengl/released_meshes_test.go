package opengl

import (
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/scene"
)

// framesUntilPlannerLetsGo is past two of the planner's sweeps (sceneplan's framesBetweenSweeps,
// 60), after which it holds no mesh the frames no longer draw.
const framesUntilPlannerLetsGo = 2*60 + 2

// A mesh the program replaced is deleted from the GPU once it is collected: its vertex array and
// buffers name nothing any more. Before, they stayed for as long as the context lived.
func TestAReplacedMeshIsDeletedFromTheGPU(test *testing.T) {
	collectortest.Settle(test) // cleanups left by earlier tests do not eat into this one's wait
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	buffers, _, found := (*handles.In[SceneRenderer, *meshBuffers](&world.Nodes[0].Mesh.GPU)).Of(renderer.self)
	if !found {
		test.Fatal("the first quad has no buffers")
	}
	old := *buffers
	world.Nodes = []*scene.Node{texturedQuad(1.1, world.Nodes[1].Mesh.Material)}
	for range framesUntilPlannerLetsGo {
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	}
	deleted := collectortest.WaitFor(func() bool {
		return !gl.IsVertexArray(old.vertexArray) && !gl.IsBuffer(old.vertexBuffer) && !gl.IsBuffer(old.indexBuffer)
	}, func() { renderer.Draw(world, lens, texturedWidth, texturedHeight, 0) })
	if !deleted {
		test.Error("a replaced mesh's vertex array and buffers are still on the GPU")
	}
	if old.uvBuffer != 0 && gl.IsBuffer(old.uvBuffer) {
		test.Error("a replaced mesh's UV buffer is still on the GPU")
	}
}
