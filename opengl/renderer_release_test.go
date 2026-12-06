package opengl

import (
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/internal/handles"
)

// Hunter q, round 226: gles's SceneRenderer has Release, "for a program that makes a renderer
// again on a context that lives on (a renderer made again with other fonts)", and a87 made a
// released one let go of the meshes it drew. opengl's has neither: a desktop program that makes
// its scene renderer again in a window that stays open (other fonts, a view closed and opened)
// leaves the old one's programs, mesh buffers and textures on the GPU for as long as the window
// lives, as no cleanup of a renderer deletes them.

// A scene renderer the program is done with deletes what it made in a context that lives on.
func TestASceneRendererCanLetGoOfWhatItMadeInALivingContext(test *testing.T) {
	test.Skip("hunter: opengl's SceneRenderer has no Release, so one made again in a living window leaves its GPU objects (round 226)")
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
