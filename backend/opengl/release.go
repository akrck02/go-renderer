package opengl

import (
	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/internal/sceneplan"
)

// Letting go of what a scene renderer made in its window's context, for a program that makes a
// renderer again in a window that stays open (other fonts, a view closed and opened again). A
// window closed takes its context's objects with it, and needs none of this.

// Release deletes everything the renderer made in its context: its programs, its meshes' buffers
// and instance batches, its textures, its shadow and ground depth maps, the sky's, and the overlay's. It
// also lets go of the meshes its frames drew, so a released renderer the program still holds keeps
// none of them from the collector. The renderer must not draw again; releasing it again does
// nothing: the context may have given those names to another renderer's objects since.
func (renderer *SceneRenderer) Release() {
	if renderer.released {
		return
	}
	renderer.released = true
	gl.UseProgram(0) // a program in use is only marked for deletion, and stays while it is
	renderer.deleteMadeObjects()
	renderer.textures.deleteAll()
	renderer.dataTextures.deleteAll()
	renderer.sky.delete()
	renderer.shadow.delete()
	renderer.groundDepth.delete()
	gl.DeleteProgram(renderer.sceneProgram.handle)
	renderer.profiler.delete()
	renderer.overlay.Release()
	renderer.planner = sceneplan.NewPlanner(instanceBatches{owner: renderer.self})
}

// deleteMadeObjects deletes the meshes' buffers, instance batches and shadings' programs the
// renderer made.
func (renderer *SceneRenderer) deleteMadeObjects() {
	gl.BindVertexArray(0)
	renderer.batches.DeleteAll()
	renderer.meshes.DeleteAll()
	renderer.shadings.DeleteAll()
}

// undoList is what a constructor made so far, to delete when a later step fails.
type undoList []func()

// add keeps a deletion for what a step just made.
func (list *undoList) add(deletion func()) { *list = append(*list, deletion) }

// undo deletes everything made so far, newest first, and returns the error that stopped it. A
// program in use is only marked for deletion, so none is left in use first.
func (list undoList) undo(err error) error {
	gl.UseProgram(0)
	for index := len(list) - 1; index >= 0; index-- {
		list[index]()
	}
	return err
}

// deleteAll deletes every texture of the store and its placeholder.
func (store *textureStore) deleteAll() {
	store.textures.DeleteAll()
	store.shrunk.Clear()
	gl.DeleteTextures(1, &store.placeholder)
}

// delete deletes the sky's programs, placeholders and constellations, and the textures of the
// images its scenes showed.
func (renderer *skyRenderer) delete() {
	gl.DeleteProgram(renderer.program.handle)
	gl.DeleteProgram(renderer.constellationProgram.handle)
	gl.DeleteVertexArrays(1, &renderer.emptyArray)
	gl.DeleteTextures(1, &renderer.placeholders.panorama)
	gl.DeleteTextures(1, &renderer.placeholders.cube)
	for _, buffers := range renderer.constellations {
		gl.DeleteBuffers(1, &buffers.vertexBuffer)
		gl.DeleteVertexArrays(1, &buffers.vertexArray)
	}
	renderer.constellations = nil
	for _, use := range renderer.uses {
		for _, image := range use.images {
			if image != nil {
				forgetSkyImage(renderer.owner, image)
			}
		}
	}
	renderer.uses = nil
}

// delete deletes the ground depth map's depth texture, framebuffer and programs.
func (depthMap *groundDepthMap) delete() {
	gl.DeleteTextures(1, &depthMap.depthTexture)
	if depthMap.framebuffer != 0 {
		gl.DeleteFramebuffers(1, &depthMap.framebuffer)
	}
	depthMap.programs.delete()
}

// delete deletes the profiler's timer queries.
func (profiler *passProfiler) delete() {
	for pass, query := range profiler.queries {
		gl.DeleteQueries(1, &query)
		delete(profiler.queries, pass)
	}
}
