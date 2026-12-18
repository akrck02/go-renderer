package gles

import "github.com/akrck02/go-renderer/internal/sceneplan"

// Letting go of what a renderer made in its graphics context, for a program that makes a renderer
// again on a context that lives on (a page that swaps its scene for a flat view, a renderer made
// again with other fonts). A context that is lost or destroyed takes its objects with it, and needs
// none of this.

// Release deletes everything the renderer made in its context: its programs, its meshes' buffers,
// its textures, the overlay's atlases and buffers. The renderer must not draw again. Releasing it
// again does nothing: the context may have given those names to another renderer's objects since.
// It also lets go of the meshes its frames drew, so a released renderer the program still holds
// keeps none of them from the collector (and other renderers' buffers of them from being deleted).
func (renderer *SceneRenderer) Release() {
	if renderer.quads.deleted {
		return
	}
	renderer.functions.UseProgram(0) // a program in use is only marked for deletion, and stays while it is
	renderer.planner = sceneplan.NewPlanner(sceneplan.MergingStore{})
	renderer.meshes.made.DeleteReleased()
	renderer.meshes.deleteAll()
	renderer.textures.deleteAll()
	renderer.dataTextures.deleteAll()
	renderer.program.deleteProgram()
	renderer.shadings.DeleteAll()
	renderer.quads.deleteAll()
}

// Release deletes everything the renderer made in its context: its programs, the atlases and the
// buffers. The renderer must not draw again; releasing it again does nothing.
func (renderer *FlatRenderer) Release() {
	renderer.quads.deleteAll()
}

// deleteAll deletes the pass's programs, buffer and atlases, and the blur's and lights' when
// they were made; once only.
func (pass *quadPass) deleteAll() {
	if pass.deleted {
		return
	}
	pass.deleted = true
	functions := pass.functions
	functions.UseProgram(0) // as in SceneRenderer.Release: none of the pass's may be in use
	pass.program.deleteProgram()
	pass.linearProgram.deleteProgram()
	functions.DeleteBuffer(pass.vertexBuffer)
	functions.DeleteTexture(pass.atlasTexture)
	functions.DeleteTexture(pass.picturesTexture)
	if pass.blur != nil && pass.blur.program != nil { // one whose shaders failed made nothing
		pass.blur.release()
		pass.blur.program.deleteProgram()
		functions.DeleteBuffer(pass.blur.corners)
	}
	if pass.lights != nil && pass.lights.addProgram != nil {
		pass.lights.deleteAll()
	}
}

// deleteAll deletes the light layer's programs, buffers and target.
func (layer *lightLayer) deleteAll() {
	layer.addProgram.deleteProgram()
	layer.multiplyProgram.deleteProgram()
	layer.functions.DeleteBuffer(layer.vertexBuffer)
	layer.functions.DeleteBuffer(layer.corners)
	deleteTarget(layer.functions, layer.target)
}

// deleteProgram deletes a linked program.
func (program *program) deleteProgram() { program.functions.DeleteProgram(program.handle) }
