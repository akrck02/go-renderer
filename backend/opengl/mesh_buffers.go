package opengl

import (
	"unsafe"
	"weak"

	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
)

type meshBuffers struct {
	vertexArray, vertexBuffer, indexBuffer uint32
	uvBuffer                               uint32 // 0 until the mesh is drawn with a texture or has UVs
	elementCount                           int32
	indexed                                bool
	mesh                                   weak.Pointer[scene.Mesh] // whose they are, to forget by when deleted
}

const bytesPerFloat = 4

// firstValue points GL at a slice's first value, or at nothing for an empty slice. gl.Ptr does
// the same, but takes an interface: handing it the slice copies the slice's header to the heap
// on every call, which a frame cannot afford.
func firstValue[Value any](values []Value) unsafe.Pointer {
	if len(values) == 0 {
		return nil
	}
	return unsafe.Pointer(&values[0])
}

func drawSingle(program *shaderProgram, buffers *meshBuffers) {
	program.setInteger("instanced", 0)
	gl.BindVertexArray(buffers.vertexArray)
	if buffers.indexed {
		gl.DrawElementsWithOffset(gl.TRIANGLES, buffers.elementCount, gl.UNSIGNED_INT, 0)
	} else {
		gl.DrawArrays(gl.TRIANGLES, 0, buffers.elementCount)
	}
}

func drawInstanced(program *shaderProgram, batch *instanceBatch, count int) {
	program.setInteger("instanced", 1)
	gl.BindVertexArray(batch.vertexArray)
	if batch.mesh.indexed {
		gl.DrawElementsInstanced(gl.TRIANGLES, batch.mesh.elementCount, gl.UNSIGNED_INT, unsafe.Pointer(nil), int32(count))
	} else {
		gl.DrawArraysInstanced(gl.TRIANGLES, 0, batch.mesh.elementCount, int32(count))
	}
}

// uploadMesh returns a mesh's GPU buffers in the owner's context, creating them the first time and
// filling them again when the mesh changed: a version other than the one they hold.
func uploadMesh(owner contextOwner, mesh *scene.Mesh) *meshBuffers {
	current := mesh.TakeChanges()
	contexts := handles.In[SceneRenderer, *meshBuffers](&mesh.GPU)
	if len(*contexts) > 1 {
		contexts.DropGone() // a renderer replaced before a collection leaves its buffers here
	}
	buffers, version, found := contexts.Of(owner)
	if found && version == current {
		return buffers
	}
	if !found {
		buffers = buffersMadeFor(owner, mesh)
	}
	contexts.Set(owner, buffers, current)
	gl.BindVertexArray(buffers.vertexArray)
	fillVertexBuffer(buffers.vertexBuffer, interleavedVertices(owner, mesh))
	describeVertexLayout()
	fillIndexBuffer(buffers, mesh)
	uvs := sceneplan.UVsToDraw(mesh, mesh.Material)
	if uvs == nil && buffers.uvBuffer != 0 {
		uvs = mesh.SurfaceUVs() // it was drawn textured before: its UVs must follow its new vertices
	}
	if uvs != nil {
		fillUVs(buffers, uvs)
		attachUVs(buffers.vertexArray, buffers.uvBuffer)
	}
	gl.BindVertexArray(0)
	return buffers
}

// buffersMadeFor are the buffers the owner made for a mesh before its GPU slot was written over
// (*mesh = rebuilt), so a rebuild fills them again rather than leaving them on the GPU until the
// mesh is collected; or new buffers, deleted once it is.
func buffersMadeFor(owner contextOwner, mesh *scene.Mesh) *meshBuffers {
	renderer := owner.Value()
	if renderer == nil { // only a renderer that draws uploads, so it lives
		return newMeshBuffers()
	}
	address := weak.Make(mesh)
	if buffers, made := renderer.meshesByAddress[address]; made {
		return buffers
	}
	buffers := newMeshBuffers()
	buffers.mesh = address
	renderer.meshesByAddress[address] = buffers
	handles.Keep(renderer.meshes, mesh, buffers)
	return buffers
}

// interleavedVertices packs a mesh's vertices for its vertex buffer into a slice the owner keeps,
// so a mesh changed every frame (a flag in the wind) is uploaded without making garbage.
// The slice is only read until the next upload, which writes over it.
func interleavedVertices(owner contextOwner, mesh *scene.Mesh) []float32 {
	renderer := owner.Value()
	if renderer == nil { // only a renderer that draws uploads, so it lives, as uploadMesh also assumes
		return sceneplan.InterleaveVertices(mesh)
	}
	renderer.interleaved = sceneplan.AppendInterleavedVertices(renderer.interleaved[:0], mesh)
	return renderer.interleaved
}

// uvAttribute is the vertex attribute of the UVs. They have a buffer of their own, so a mesh
// drawn without a texture uploads none; with no buffer attached, the attribute reads (0, 0),
// which an untextured draw does not use.
const uvAttribute = 8

// fillUVs uploads a mesh's UVs, making their buffer the first time.
func fillUVs(buffers *meshBuffers, uvs []float32) {
	if buffers.uvBuffer == 0 {
		gl.GenBuffers(1, &buffers.uvBuffer)
	}
	fillVertexBuffer(buffers.uvBuffer, uvs)
}

// attachUVs makes a vertex array read the UVs of a buffer.
func attachUVs(vertexArray, uvBuffer uint32) {
	gl.BindVertexArray(vertexArray)
	gl.BindBuffer(gl.ARRAY_BUFFER, uvBuffer)
	gl.EnableVertexAttribArray(uvAttribute)
	gl.VertexAttribPointerWithOffset(uvAttribute, 2, gl.FLOAT, false, 2*bytesPerFloat, 0)
}

// ensureUVs gives a mesh's buffers UVs when it is drawn with a texture but was uploaded without
// (a simpler version of a textured mesh, a material given a texture later), once.
func ensureUVs(buffers *meshBuffers, mesh *scene.Mesh, material *scene.Material) {
	if buffers.uvBuffer != 0 || !sceneplan.IsTextured(material) {
		return
	}
	fillUVs(buffers, sceneplan.UVsToDraw(mesh, material))
	attachUVs(buffers.vertexArray, buffers.uvBuffer)
	gl.BindVertexArray(0)
}

// deleteMesh deletes a mesh's vertex array and buffers, and forgets them.
func (renderer *SceneRenderer) deleteMesh(buffers *meshBuffers) {
	delete(renderer.meshesByAddress, buffers.mesh)
	gl.DeleteVertexArrays(1, &buffers.vertexArray)
	gl.DeleteBuffers(1, &buffers.vertexBuffer)
	gl.DeleteBuffers(1, &buffers.indexBuffer)
	if buffers.uvBuffer != 0 {
		gl.DeleteBuffers(1, &buffers.uvBuffer)
	}
}

func newMeshBuffers() *meshBuffers {
	buffers := &meshBuffers{}
	gl.GenVertexArrays(1, &buffers.vertexArray)
	gl.GenBuffers(1, &buffers.vertexBuffer)
	gl.GenBuffers(1, &buffers.indexBuffer)
	return buffers
}

func fillVertexBuffer(buffer uint32, data []float32) {
	gl.BindBuffer(gl.ARRAY_BUFFER, buffer)
	if len(data) > 0 {
		gl.BufferData(gl.ARRAY_BUFFER, len(data)*bytesPerFloat, firstValue(data), gl.STATIC_DRAW)
	}
}

func describeVertexLayout() {
	stride := int32(sceneplan.FloatsPerVertex * bytesPerFloat)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointerWithOffset(0, 3, gl.FLOAT, false, stride, 0)
	gl.EnableVertexAttribArray(1)
	gl.VertexAttribPointerWithOffset(1, 3, gl.FLOAT, false, stride, 3*bytesPerFloat)
	gl.EnableVertexAttribArray(2)
	gl.VertexAttribPointerWithOffset(2, 4, gl.FLOAT, false, stride, 6*bytesPerFloat)
}

func fillIndexBuffer(buffers *meshBuffers, mesh *scene.Mesh) {
	buffers.indexed = len(mesh.Indices) > 0
	if !buffers.indexed {
		buffers.elementCount = int32(mesh.VertexCount())
		return
	}
	gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, buffers.indexBuffer)
	gl.BufferData(gl.ELEMENT_ARRAY_BUFFER, len(mesh.Indices)*4, firstValue(mesh.Indices), gl.STATIC_DRAW)
	buffers.elementCount = int32(len(mesh.Indices))
}

func fillInstanceBuffer(buffer uint32, data []float32) {
	gl.BindBuffer(gl.ARRAY_BUFFER, buffer)
	if len(data) > 0 {
		gl.BufferData(gl.ARRAY_BUFFER, len(data)*bytesPerFloat, firstValue(data), gl.DYNAMIC_DRAW)
	}
}

// describeInstanceLayout binds attributes 3-6 (matrix columns) and 7 (color), one per instance.
func describeInstanceLayout() {
	stride := int32(sceneplan.FloatsPerInstance * bytesPerFloat)
	for column := uint32(0); column < 5; column++ {
		attribute := 3 + column
		gl.EnableVertexAttribArray(attribute)
		gl.VertexAttribPointerWithOffset(attribute, 4, gl.FLOAT, false, stride, uintptr(column*4*bytesPerFloat))
		gl.VertexAttribDivisor(attribute, 1)
	}
}
