package opengl

import (
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// commandDrawer makes the GPU calls of the planner's walk over a frame's commands
// (sceneplan.Drawer) in a pass, with a program: the scene's in the main pass; in the shadow pass
// the depth program a caster's material asks for (plain or masked), which a level's can change.
type commandDrawer struct {
	renderer *SceneRenderer
	program  *shaderProgram
	which    sceneplan.Pass
}

// SetBlending mixes what is drawn next with what is behind it (setBlending).
func (drawer *commandDrawer) SetBlending(blending sceneplan.Blending) { setBlending(blending) }

// BeginCommand sets the command's place, and in the main pass its program, material and lights.
func (drawer *commandDrawer) BeginCommand(command sceneplan.Command) {
	if drawer.which == sceneplan.MainPass {
		drawer.useProgramFor(command.Material)
		drawer.setSurface(command, command.Material)
	}
	drawer.place(command, command.Material)
}

// useProgramFor makes the program a material is drawn with the drawer's, when it is another.
func (drawer *commandDrawer) useProgramFor(material *scene.Material) bool {
	program := drawer.renderer.programFor(material)
	if program == drawer.program {
		return false
	}
	drawer.program = program
	drawer.renderer.useProgram(program)
	return true
}

// setSurface sets, in the main pass, the material a command is drawn with, the sea's tides and
// the command's lights.
func (drawer *commandDrawer) setSurface(command sceneplan.Command, material *scene.Material) {
	renderer, program := drawer.renderer, drawer.program
	renderer.setMaterial(program, material)
	program.setInteger("levelVariationEnabled", boolToInteger(command.SeaSurface && renderer.levelVariation.active))
	program.setInteger("seaSurface", boolToInteger(command.SeaSurface))
	renderer.setDrawLights(program, command.Lights)
}

// place sets where the program draws a command, bent by the command's sway, with a material's bias.
func (drawer *commandDrawer) place(command sceneplan.Command, material *scene.Material) {
	drawer.program.setModel(command.World)
	drawer.program.setFloat("sway", command.Material.Sway)
	drawer.program.setFloat("depthBias", passBias(material, drawer.which))
}

// SwitchMaterial sets a level's material, by its program in the main pass and by its depth
// program in the shadow pass; a program it switches to needs the command's place too.
func (drawer *commandDrawer) SwitchMaterial(command sceneplan.Command, material *scene.Material) {
	if drawer.which == sceneplan.MainPass {
		switched := drawer.useProgramFor(material)
		if switched {
			drawer.setSurface(command, material)
			drawer.place(command, material)
			return
		}
		drawer.renderer.setMaterial(drawer.program, material)
		return
	}
	depth := drawer.renderer.shadow.programs.forMaterial(material, drawer.renderer.textures)
	if depth != drawer.program {
		drawer.program = depth
		drawer.place(command, material)
	}
}

// Draw draws a mesh, uploaded the first time, or a batch of instances in one call; each reads its
// UVs once it is drawn textured.
func (drawer *commandDrawer) Draw(batch sceneplan.Batch, material *scene.Material) {
	instances, _ := batch.Handle.(*instanceBatch)
	if instances == nil {
		buffers := uploadMesh(drawer.renderer.self, batch.Mesh)
		if drawer.which == sceneplan.MainPass {
			ensureUVs(buffers, batch.Mesh, material)
		}
		drawSingle(drawer.program, buffers)
		return
	}
	instances.ensureUVs(batch.Mesh, material)
	drawInstanced(drawer.program, instances, batch.Count)
}

// passBias is the depth bias a pass draws a material with: its own in the main pass, which the
// bias is for, and none in the depth-only ones (the sun's shadow map, the seabed), which see the
// world from elsewhere and are never given the camera's position.
func passBias(material *scene.Material, which sceneplan.Pass) float32 {
	if which != sceneplan.MainPass {
		return 0
	}
	return material.DepthBias
}

// instanceBatch is an instance buffer drawn with one version of the mesh.
type instanceBatch struct {
	vertexArray, instanceBuffer uint32
	mesh                        *meshBuffers
	hasUVs                      bool // its vertex array reads the mesh's UVs
}

// ensureUVs makes the batch read its mesh's UVs when it is drawn with a texture, once.
func (batch *instanceBatch) ensureUVs(mesh *scene.Mesh, material *scene.Material) {
	if batch.hasUVs || !sceneplan.IsTextured(material) {
		return
	}
	ensureUVs(batch.mesh, mesh, material)
	attachUVs(batch.vertexArray, batch.mesh.uvBuffer)
	gl.BindVertexArray(0)
	batch.hasUVs = true
}

// instanceBatches keeps the planner's instance batches in OpenGL buffers, in the owner's context.
type instanceBatches struct {
	owner contextOwner
}

// FillBatch uploads a batch's instances. A batch drawn with another mesh (another level of
// detail) is made again, as its vertex array reads that mesh's buffers.
func (batches instanceBatches) FillBatch(handle any, mesh *scene.Mesh, packed []float32) any {
	buffers := uploadMesh(batches.owner, mesh)
	batch, _ := handle.(*instanceBatch)
	if batch != nil && batch.mesh != buffers {
		releaseBatch(batches.owner, batch)
		batch = nil
	}
	if batch == nil {
		batch = newInstanceBatch(batches.owner, buffers)
	}
	if len(packed) > 0 {
		fillInstanceBuffer(batch.instanceBuffer, packed)
	}
	return batch
}

// releaseBatch deletes what a batch owns, its vertex array and instance buffer, once; its mesh's
// buffers stay, as other batches draw them.
func releaseBatch(owner contextOwner, batch *instanceBatch) {
	if renderer := owner.Value(); renderer != nil {
		if _, made := renderer.made.batches[batch]; !made { // Release deleted it already
			return
		}
		delete(renderer.made.batches, batch)
	}
	gl.DeleteVertexArrays(1, &batch.vertexArray)
	gl.DeleteBuffers(1, &batch.instanceBuffer)
}

// ForgetBatch deletes a batch the planner will not draw again: its vertex array and instance buffer.
func (batches instanceBatches) ForgetBatch(handle any) {
	if batch, _ := handle.(*instanceBatch); batch != nil {
		releaseBatch(batches.owner, batch)
	}
}

// RewriteInstances replaces some instances of a batch in place.
func (instanceBatches) RewriteInstances(handle any, position int, packed []float32) {
	batch := handle.(*instanceBatch)
	gl.BindBuffer(gl.ARRAY_BUFFER, batch.instanceBuffer)
	gl.BufferSubData(gl.ARRAY_BUFFER, position*sceneplan.FloatsPerInstance*bytesPerFloat, len(packed)*bytesPerFloat, firstValue(packed))
}

// newInstanceBatch creates a vertex array that combines a mesh with its own instance buffer, in
// the owner's context.
func newInstanceBatch(owner contextOwner, mesh *meshBuffers) *instanceBatch {
	batch := &instanceBatch{mesh: mesh}
	if renderer := owner.Value(); renderer != nil {
		renderer.made.batches[batch] = struct{}{}
	}
	gl.GenVertexArrays(1, &batch.vertexArray)
	gl.GenBuffers(1, &batch.instanceBuffer)
	gl.BindVertexArray(batch.vertexArray)
	gl.BindBuffer(gl.ARRAY_BUFFER, mesh.vertexBuffer)
	describeVertexLayout()
	if mesh.indexed {
		gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, mesh.indexBuffer)
	}
	gl.BindBuffer(gl.ARRAY_BUFFER, batch.instanceBuffer)
	describeInstanceLayout()
	if mesh.uvBuffer != 0 {
		attachUVs(batch.vertexArray, mesh.uvBuffer)
		batch.hasUVs = true
	}
	gl.BindVertexArray(0)
	return batch
}
