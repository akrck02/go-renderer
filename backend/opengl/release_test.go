package opengl

import (
	"strconv"
	"testing"
	"weak"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/water"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// A scene renderer the program is done with deletes what it made in a context that lives on.
func TestASceneRendererCanLetGoOfWhatItMadeInALivingContext(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	buffers, _, found := (*handles.In[SceneRenderer, *meshBuffers](&world.Nodes[0].Mesh.GPU)).Of(renderer.self)
	if !found {
		test.Fatal("the first quad has no buffers")
	}
	vertexArray := buffers.vertexArray
	releaser, canRelease := any(renderer).(interface{ Release() })
	if !canRelease {
		test.Fatal("opengl.SceneRenderer has no Release, as gles.SceneRenderer has: what it made stays in the context")
	}
	releaser.Release()
	if gl.IsVertexArray(vertexArray) {
		test.Error("a released renderer's mesh is still on the GPU")
	}
}

// A released renderer leaves no texture or program of its own, and releasing it again (two owners
// of one view that both clean up) deletes nothing of a renderer made since, though the context
// may have given it the same names.
func TestAReleasedRendererLeavesNothingAndASecondReleaseDeletesNothingElse(test *testing.T) {
	first := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	first.Draw(world, lens, texturedWidth, texturedHeight, 0)
	var textures []uint32
	for _, node := range world.Nodes {
		if uploaded, _, _ := first.textures.textures.Find(node.Mesh.Material.Texture); uploaded != nil {
			textures = append(textures, uploaded.Handle)
		}
	}
	program := first.sceneProgram.handle
	first.Release()
	for _, texture := range textures {
		if gl.IsTexture(texture) {
			test.Errorf("a released renderer's texture %d is still on the GPU", texture)
		}
	}
	if gl.IsProgram(program) {
		test.Error("a released renderer's scene program is still on the GPU")
	}
	second := newTestSceneRenderer(test)
	world, lens = twoTintedQuads()
	second.Draw(world, lens, texturedWidth, texturedHeight, 0)
	buffers, _, _ := (*handles.In[SceneRenderer, *meshBuffers](&world.Nodes[0].Mesh.GPU)).Of(second.self)
	first.Release()
	if !gl.IsProgram(second.sceneProgram.handle) || !gl.IsVertexArray(buffers.vertexArray) {
		test.Error("a second Release of the first renderer deleted the second's program or mesh")
	}
	second.Release()
}

// largestNameLooked is how many names of each kind liveNames looks at: far more than one scene
// renderer makes, so whatever a failed one leaves is among them.
const largestNameLooked = 2048

// liveNames is every program, texture, buffer, vertex array and framebuffer name the context holds
// up to largestNameLooked, each kind with its own prefix.
func liveNames() map[string]bool {
	kinds := map[string]func(uint32) bool{"program": gl.IsProgram, "texture": gl.IsTexture,
		"buffer": gl.IsBuffer, "vertex array": gl.IsVertexArray, "framebuffer": gl.IsFramebuffer}
	live := map[string]bool{}
	for kind, isLive := range kinds {
		for name := uint32(1); name <= largestNameLooked; name++ {
			if isLive(name) {
				live[kind+" "+strconv.FormatUint(uint64(name), 10)] = true
			}
		}
	}
	return live
}

// A scene renderer that cannot be made (here its ground depth map, larger than any texture) deletes
// what the steps before the failing one made: a program that tries again with other settings, or
// goes on without a scene, keeps nothing on the GPU it cannot reach.
func TestASceneRendererThatCannotBeMadeLeavesNothingBehind(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	var largestSide int32
	gl.GetIntegerv(gl.MAX_TEXTURE_SIZE, &largestSide)
	before := liveNames()
	renderer, err := newSceneRenderer(overlay.Fonts{}, 2*largestSide)
	if err == nil {
		renderer.Release()
		test.Fatal("a ground depth map larger than any texture was made")
	}
	for name := range liveNames() {
		if !before[name] {
			test.Errorf("the %s is left on the GPU by a renderer that was never made", name)
		}
	}
}

// A released renderer that the program still holds never takes from its queues again, so the
// batch of a set of instances collected after Release must not be queued: a program that keeps
// its released renderer and builds its instances anew would pile up batches in it forever.
func TestAReleasedRendererQueuesNoBatchOfASetCollectedLater(test *testing.T) {
	collectortest.Settle(test)
	openTestContext(test, lightTestSide, lightTestSide)
	renderer := newTestSceneRenderer(test)
	world, camera := nightGround()
	water.NewSea(water.SeaSettings{Level: -1, Size: 100}).AddTo(world)
	tile := world.Nodes[0]
	tile.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
	renderer.Draw(world, camera, lightTestSide, lightTestSide, 0)
	if _, _, found := (*handles.In[SceneRenderer, *instanceBatch](&tile.Instances.GPU)).Of(renderer.self); !found {
		test.Fatal("the ground depth map made no batch for the tile's instances")
	}
	renderer.Release()
	collected := weak.Make(tile.Instances)
	tile.Instances = nil
	if !collectortest.WaitFor(func() bool { return collected.Value() == nil }, func() {}) {
		test.Fatal("the set of instances was never collected")
	}
	collectortest.Settle(test) // every cleanup queued so far, the batch's included, has run
	if queued := renderer.batches.Queued(); queued != 0 {
		test.Errorf("the released renderer queued %d batches of a set collected after Release", queued)
	}
}
