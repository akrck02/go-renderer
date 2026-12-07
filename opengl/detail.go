package opengl

import (
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// drawGeometry draws a command's mesh as seen from a viewpoint: culled against it and at the
// level of detail its apparent size calls for (sceneplan chooses). Materials must already be set.
func (renderer *SceneRenderer) drawGeometry(program *shaderProgram, command sceneplan.Command, view sceneplan.Viewpoint, which sceneplan.Pass) {
	program.setModel(command.World)
	program.setFloat("sway", command.Material.Sway)
	program.setFloat("depthBias", passBias(command.Material, which))
	if command.Node.Instances != nil {
		renderer.drawVisibleInstances(program, command, view, which)
		return
	}
	mesh, visible := renderer.planner.MeshToDraw(command, view)
	if !visible {
		return
	}
	buffers := uploadMesh(renderer.self, mesh)
	if which == sceneplan.MainPass {
		ensureUVs(buffers, mesh, command.Material)
	}
	drawSingle(program, buffers)
	renderer.planner.Count(which, mesh, 0)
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

// drawVisibleInstances draws the visible cells of an instanced node, one call per level of detail,
// each level in its own material: in the shadow pass too, so a level cut out as a card casts the
// shadow of its picture, not of the finer version's.
func (renderer *SceneRenderer) drawVisibleInstances(program *shaderProgram, command sceneplan.Command, view sceneplan.Viewpoint, which sceneplan.Pass) {
	drawn := command.Material // the material set for the command
	for _, batch := range renderer.planner.InstanceBatches(command, view, which) {
		buffers, _ := batch.Handle.(*instanceBatch)
		if buffers == nil || batch.Count == 0 {
			continue
		}
		if material := sceneplan.LevelMaterial(batch.Mesh, command.Material); material != drawn {
			program = renderer.switchMaterial(program, command, material, which)
			drawn = material
		}
		buffers.ensureUVs(batch.Mesh, drawn)
		drawInstanced(program, buffers, batch.Count)
		renderer.planner.Count(which, batch.Mesh, batch.Count)
	}
}

// switchMaterial sets a level's material for the rest of a command's batches and gives back the
// program to draw them with: the scene's in the main pass; in the shadow pass the depth program
// the material asks for (plain or masked), which then needs the command's own uniforms too.
func (renderer *SceneRenderer) switchMaterial(program *shaderProgram, command sceneplan.Command, material *scene.Material, which sceneplan.Pass) *shaderProgram {
	if which == sceneplan.MainPass {
		renderer.setMaterial(material)
		return program
	}
	depth := renderer.shadow.programs.forMaterial(material, renderer.textures)
	if depth != program {
		depth.setModel(command.World)
		depth.setFloat("sway", command.Material.Sway)
		depth.setFloat("depthBias", passBias(material, which))
	}
	return depth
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
