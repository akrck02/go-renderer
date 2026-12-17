package opengl

import (
	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/internal/sceneplan"
)

// Letting go of what a scene renderer made in its window's context, for a program that makes a
// renderer again in a window that stays open (other fonts, a view closed and opened again). A
// window closed takes its context's objects with it, and needs none of this.

// madeObjects are what a renderer made on the GPU and keeps in a scene's things, not in itself:
// meshes' buffers, instance batches, level variations' textures and shadings' programs. Release
// finds them here. A shading's program is kept until Release, as a variation's texture is: a
// program makes few shadings, and keeps them.
type madeObjects struct {
	meshes     map[*meshBuffers]struct{}
	batches    map[*instanceBatch]struct{}
	variations map[uint32]struct{}
	shadings   map[*shaderProgram]struct{} // the programs built for shadings (shadingProgram)
}

func newMadeObjects() madeObjects {
	return madeObjects{meshes: map[*meshBuffers]struct{}{}, batches: map[*instanceBatch]struct{}{},
		variations: map[uint32]struct{}{}, shadings: map[*shaderProgram]struct{}{}}
}

// Release deletes everything the renderer made in its context: its programs, its meshes' buffers
// and instance batches, its textures, its shadow and seabed maps, the sky's, and the overlay's. It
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
	renderer.seabed.delete()
	gl.DeleteTextures(1, &renderer.levelVariation.placeholder)
	gl.DeleteProgram(renderer.sceneProgram.handle)
	renderer.profiler.delete()
	renderer.overlay.Release()
	renderer.planner = sceneplan.NewPlanner(instanceBatches{owner: renderer.self})
}

// deleteMadeObjects deletes the meshes' buffers, instance batches, level variations' textures and
// shadings' programs the renderer made.
func (renderer *SceneRenderer) deleteMadeObjects() {
	gl.BindVertexArray(0)
	for batch := range renderer.made.batches {
		releaseBatch(renderer.self, batch)
	}
	for buffers := range renderer.made.meshes {
		renderer.deleteMesh(buffers)
	}
	for texture := range renderer.made.variations {
		gl.DeleteTextures(1, &texture)
	}
	clear(renderer.made.variations)
	for program := range renderer.made.shadings {
		gl.DeleteProgram(program.handle)
	}
	clear(renderer.made.shadings)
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

// deleteReleasedBatches deletes the batches of instance sets drawn whole (wholeInstances) that the
// program let go of since the last frame (and the collector freed): a program that builds its
// instances anew again and again would otherwise fill the GPU's memory, and made.batches, with
// sets it no longer draws. The planner forgets its own batches (ForgetBatch).
func (renderer *SceneRenderer) deleteReleasedBatches() {
	renderer.batchesLetGo = renderer.releasedBatches.Take(renderer.batchesLetGo)
	for _, batch := range renderer.batchesLetGo {
		releaseBatch(renderer.self, batch)
	}
	clear(renderer.batchesLetGo)
}

// deleteAll deletes every texture of the store and its placeholder.
func (store *textureStore) deleteAll() {
	store.textures.DeleteAll()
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

// delete deletes the seabed map's depth texture, framebuffer and programs.
func (seabed *seabedMap) delete() {
	gl.DeleteTextures(1, &seabed.depthTexture)
	if seabed.framebuffer != 0 {
		gl.DeleteFramebuffers(1, &seabed.framebuffer)
	}
	seabed.programs.delete()
}

// delete deletes the profiler's timer queries.
func (profiler *passProfiler) delete() {
	for pass, query := range profiler.queries {
		gl.DeleteQueries(1, &query)
		delete(profiler.queries, pass)
	}
}
