package gles

import (
	"slices"
	"weak"

	"github.com/akrck02/go-renderer/internal/fitting"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
)

// largestShortIndex is one past the largest index drawn with 16-bit indices: 65,535 itself is
// left alone, as OpenGL ES 3 and WebGL2 read it as the end of a strip.
const largestShortIndex = 0xFFFF

// meshStore keeps the scene's meshes on the GPU, fitted to the device: uploaded the first time
// they are drawn and again when Dirty, in one piece or, where the device's indices cannot number
// every vertex, in several. It belongs to one renderer, in one graphics context.
type meshStore struct {
	functions Functions
	// arrays is functions' vertex array objects, nil where the context has none; boundArray is
	// the one bound, 0 for the context's own.
	arrays     VertexArrays
	boundArray VertexArray
	limits     Limits   // what the device takes, as the renderer's overlay pass asked it
	notices    *notices // which tell, once, that a mesh was split
	self       weak.Pointer[meshStore]
	// released holds the buffers of meshes the program let go of, to delete at the next frame;
	// letGo is the slice they are taken into, reused.
	released *handles.Released[*meshBuffers]
	letGo    []*meshBuffers
	made     map[*meshBuffers]struct{} // every mesh's buffers it made and has not deleted, for Release
	// vertices and shortIndices are where a mesh is written before it is sent, kept between
	// uploads: a merged batch whose instance moved is sent again every frame, and the GPU copies
	// what it is sent.
	vertices     []float32
	shortIndices []uint16
}

func newMeshStore(functions Functions, limits Limits, told *notices) *meshStore {
	store := &meshStore{functions: functions, limits: limits, notices: told, released: &handles.Released[*meshBuffers]{},
		made: map[*meshBuffers]struct{}{}}
	store.arrays, _ = functions.(VertexArrays) // nil without them: each draw describes its vertices
	store.self = weak.Make(store)
	return store
}

// meshOnContexts is a mesh's buffers in each graphics context that draws it (Mesh.GPU), each
// with the store that made them (see package handles). A phone destroys the graphics context
// when the application goes to the background, and the window makes a new renderer when it
// comes back: buffers of a store that is gone name nothing, and are dropped.
type meshOnContexts = handles.List[meshStore, *meshBuffers]

// meshBuffers is a mesh on the GPU, in the graphics context of the store that uploaded it.
type meshBuffers struct {
	// pieces are what the mesh is drawn in: one, unless the device reads no indices large
	// enough to number its vertices. Pieces a smaller mesh no longer needs are kept past the
	// slice's length, with their buffers, for the next upload.
	pieces  []meshPiece
	indexed bool
	hasUVs  bool // the pieces have UV buffers, filled
}

// meshPiece is part of a mesh on the GPU, drawn in one call.
type meshPiece struct {
	vertexBuffer Buffer
	indexBuffer  Buffer
	uvBuffer     Buffer // 0 until the mesh is drawn with a texture or has UVs
	count        int    // indices, or vertices when the mesh has no indices
	// vertexArray holds the piece's layout where the context has vertex array objects; 0 until
	// first drawn. uvsOn says whether its UV attribute is on, which only textured draws want.
	vertexArray VertexArray
	uvsOn       bool
	indexKind   Enum // UnsignedShort, or UnsignedInt for a mesh whose indices need it
	// vertices are the mesh's vertices the piece holds, in its order; nil when it holds them all
	vertices []uint32
}

// drawMesh draws a mesh with a material, reading its UVs when the material is textured.
func (renderer *SceneRenderer) drawMesh(mesh *scene.Mesh, material *scene.Material) {
	buffers := renderer.meshes.upload(mesh, material)
	if renderer.meshes.arrays != nil {
		renderer.meshes.drawPieces(buffers, sceneplan.IsTextured(material))
		return
	}
	functions := renderer.functions
	if !renderer.attributesOn {
		switchAttributesOn(functions)
		renderer.attributesOn = true
	}
	textured := sceneplan.IsTextured(material)
	renderer.switchUVs(textured)
	for index := range buffers.pieces {
		piece := &buffers.pieces[index]
		functions.BindBuffer(ArrayBuffer, piece.vertexBuffer)
		describeSceneVertexLayout(functions)
		if textured {
			functions.BindBuffer(ArrayBuffer, piece.uvBuffer)
			functions.DescribeVertexAttribute(uvAttribute, 2, Float, false, 2*4, 0)
		}
		if !buffers.indexed {
			functions.DrawArrays(Triangles, 0, piece.count)
			continue
		}
		functions.BindBuffer(ElementArrayBuffer, piece.indexBuffer)
		functions.DrawElements(Triangles, piece.count, piece.indexKind, 0)
	}
}

// drawPieces draws a mesh's pieces through their vertex array objects, describing each the first
// time it is drawn and its UVs when a draw first wants them or no longer does.
func (store *meshStore) drawPieces(buffers *meshBuffers, textured bool) {
	functions := store.functions
	for index := range buffers.pieces {
		piece := &buffers.pieces[index]
		store.bindVertexArray(piece)
		if textured != piece.uvsOn {
			switchPieceUVs(functions, piece, textured)
		}
		if !buffers.indexed {
			functions.DrawArrays(Triangles, 0, piece.count)
			continue
		}
		functions.DrawElements(Triangles, piece.count, piece.indexKind, 0)
	}
}

// bindVertexArray binds a piece's vertex array object, making and describing it the first time:
// its vertices, their layout and its index buffer, which the object keeps.
func (store *meshStore) bindVertexArray(piece *meshPiece) {
	if piece.vertexArray != 0 {
		store.bindArray(piece.vertexArray)
		return
	}
	functions := store.functions
	piece.vertexArray = store.arrays.CreateVertexArray()
	store.bindArray(piece.vertexArray)
	switchAttributesOn(functions)
	functions.BindBuffer(ArrayBuffer, piece.vertexBuffer)
	describeSceneVertexLayout(functions)
	functions.BindBuffer(ElementArrayBuffer, piece.indexBuffer)
}

// switchPieceUVs turns the bound piece's UV attribute on, reading its UV buffer, or off: an
// untextured draw must not read a UV buffer its mesh's new vertices left short.
func switchPieceUVs(functions Functions, piece *meshPiece, on bool) {
	piece.uvsOn = on
	if !on {
		functions.DisableVertexAttribute(uvAttribute)
		return
	}
	functions.EnableVertexAttribute(uvAttribute)
	functions.BindBuffer(ArrayBuffer, piece.uvBuffer)
	functions.DescribeVertexAttribute(uvAttribute, 2, Float, false, 2*4, 0)
}

// bindArray binds a vertex array object unless it is bound already.
func (store *meshStore) bindArray(array VertexArray) {
	if array == store.boundArray {
		return
	}
	store.arrays.BindVertexArray(array)
	store.boundArray = array
}

// unbindArray binds the context's own vertex array object again, where the context has others:
// binding an index buffer, or describing vertices, would otherwise change the last mesh drawn.
func (store *meshStore) unbindArray() {
	if store.arrays != nil {
		store.bindArray(0)
	}
}

// deleteReleased deletes the buffers and vertex array objects of the meshes the program let go of
// since the last frame (and the collector freed): a program that replaces its meshes again and
// again would otherwise fill the GPU's memory with ones it no longer draws.
func (store *meshStore) deleteReleased() {
	store.letGo = store.released.Take(store.letGo)
	if len(store.letGo) == 0 {
		return
	}
	store.unbindArray() // deleting the bound one would bind the context's own behind its back
	for _, buffers := range store.letGo {
		store.deleteBuffers(buffers)
	}
	clear(store.letGo)
}

// deleteBuffers deletes a mesh's pieces from the GPU, those a smaller upload kept too.
func (store *meshStore) deleteBuffers(buffers *meshBuffers) {
	if _, made := store.made[buffers]; !made { // Release deleted them already
		return
	}
	delete(store.made, buffers)
	for _, piece := range buffers.pieces[:cap(buffers.pieces)] {
		store.deletePiece(piece)
	}
}

// deleteAll deletes every mesh's buffers the store made, for Release.
func (store *meshStore) deleteAll() {
	store.unbindArray()
	for buffers := range store.made {
		store.deleteBuffers(buffers)
	}
}

// deletePiece deletes what a piece made on the GPU.
func (store *meshStore) deletePiece(piece meshPiece) {
	for _, buffer := range [3]Buffer{piece.vertexBuffer, piece.indexBuffer, piece.uvBuffer} {
		if buffer != 0 {
			store.functions.DeleteBuffer(buffer)
		}
	}
	if piece.vertexArray != 0 {
		store.arrays.DeleteVertexArray(piece.vertexArray)
	}
}

// upload sends a mesh to the GPU the first time it is drawn in the store's context, and again when
// it changed (Dirty, or a version other than the one its buffers hold: another context's store
// cleared the mark); its UVs go too when it has them or is drawn with a texture.
func (store *meshStore) upload(mesh *scene.Mesh, material *scene.Material) *meshBuffers {
	mesh.ClearDirty() // counted in its version, which each context's buffers are compared with
	contexts := handles.In[meshStore, *meshBuffers](&mesh.GPU)
	if len(*contexts) > 1 {
		contexts.DropGone() // a renderer replaced before a collection leaves its buffers here
	}
	buffers, version, found := contexts.Of(store.self)
	if found && version == mesh.Version() {
		if !buffers.hasUVs && sceneplan.IsTextured(material) {
			store.unbindArray()
			store.uploadUVs(buffers, sceneplan.UVsToDraw(mesh, material))
		}
		return buffers
	}
	if !found {
		buffers = &meshBuffers{}
		store.made[buffers] = struct{}{}
		handles.ReleaseWhenCollected(mesh, weak.Make(store.released), buffers)
	}
	store.unbindArray() // filling binds index buffers, which a bound vertex array object would keep
	contexts.Set(store.self, buffers, mesh.Version())
	buffers.indexed = len(mesh.Indices) > 0
	store.uploadPieces(buffers, mesh, store.fitIndices(mesh, material))
	uvs := sceneplan.UVsToDraw(mesh, material)
	if uvs == nil && buffers.hasUVs {
		uvs = mesh.SurfaceUVs() // it was drawn textured before: its UVs must follow its new vertices
	}
	buffers.hasUVs = false
	if uvs != nil {
		store.uploadUVs(buffers, uvs)
	}
	return buffers
}

// fitIndices cuts a mesh into pieces when the device cannot read indices that number all its
// vertices (an OpenGL ES 2 GPU without OES_element_index_uint), and says so once; nil otherwise.
// A translucent mesh keeps its triangles' order, which changes how they blend.
func (store *meshStore) fitIndices(mesh *scene.Mesh, material *scene.Material) []fitting.Piece {
	if !needsLargeIndices(mesh.Indices) || store.limits.ReadsLargeIndices {
		return nil
	}
	store.notices.reportOnce(MeshSplit)
	keepOrder := material != nil && sceneplan.IsTransparent(material)
	return fitting.Split(mesh.Indices, largestShortIndex, keepOrder)
}

// needsLargeIndices tells whether some index is past what 16-bit indices hold.
func needsLargeIndices(indices []uint32) bool {
	return len(indices) > 0 && slices.Max(indices) >= largestShortIndex
}

// uploadPieces fills the buffers of each piece: the whole mesh when there are no pieces.
func (store *meshStore) uploadPieces(buffers *meshBuffers, mesh *scene.Mesh, pieces []fitting.Piece) {
	store.vertices = sceneplan.AppendInterleavedVertices(store.vertices, mesh)
	vertices := store.vertices
	if pieces == nil {
		piece := store.keepPieces(buffers, 1)
		piece[0].vertices = nil
		piece[0].count = sceneplan.ElementCount(mesh)
		store.fillPiece(&piece[0], vertices, mesh.Indices)
		return
	}
	kept := store.keepPieces(buffers, len(pieces))
	for index, piece := range pieces {
		kept[index].vertices = piece.Vertices
		kept[index].count = len(piece.Indices)
		store.fillPiece(&kept[index], fitting.Gather(vertices, sceneplan.FloatsPerVertex, piece.Vertices), nil)
		store.fillShortIndices(&kept[index], piece.Indices)
	}
}

// keepPieces makes the mesh that many pieces long, reusing the pieces and buffers it had. Past
// the slice's length its capacity holds the pieces a larger upload made, or pieces with no
// buffers where append left room it never filled: those get theirs here.
func (store *meshStore) keepPieces(buffers *meshBuffers, count int) []meshPiece {
	if count > cap(buffers.pieces) {
		buffers.pieces = append(buffers.pieces[:cap(buffers.pieces)], make([]meshPiece, count-cap(buffers.pieces))...)
	}
	buffers.pieces = buffers.pieces[:count]
	functions := store.functions
	for index := range buffers.pieces {
		piece := &buffers.pieces[index]
		if piece.vertexBuffer == 0 {
			piece.vertexBuffer, piece.indexBuffer = functions.CreateBuffer(), functions.CreateBuffer()
		}
	}
	return buffers.pieces
}

// fillPiece sends a piece's vertices and, when given, the whole mesh's indices: as 16-bit indices
// whenever every one fits, on any device.
func (store *meshStore) fillPiece(piece *meshPiece, vertices []float32, indices []uint32) {
	functions := store.functions
	functions.BindBuffer(ArrayBuffer, piece.vertexBuffer)
	functions.SetBufferData(ArrayBuffer, floatBytes(vertices), StaticDraw)
	if len(indices) == 0 {
		return
	}
	if needsLargeIndices(indices) {
		piece.indexKind = UnsignedInt
		functions.BindBuffer(ElementArrayBuffer, piece.indexBuffer)
		functions.SetBufferData(ElementArrayBuffer, indexBytes(indices), StaticDraw)
		return
	}
	store.shortIndices = slices.Grow(store.shortIndices[:0], len(indices))[:len(indices)]
	for index, value := range indices {
		store.shortIndices[index] = uint16(value)
	}
	store.fillShortIndices(piece, store.shortIndices)
}

// fillShortIndices sends a piece's 16-bit indices.
func (store *meshStore) fillShortIndices(piece *meshPiece, indices []uint16) {
	piece.indexKind = UnsignedShort
	store.functions.BindBuffer(ElementArrayBuffer, piece.indexBuffer)
	store.functions.SetBufferData(ElementArrayBuffer, shortIndexBytes(indices), StaticDraw)
}

// uploadUVs fills each piece's UV buffer, making it the first time.
func (store *meshStore) uploadUVs(buffers *meshBuffers, uvs []float32) {
	functions := store.functions
	for index := range buffers.pieces {
		piece := &buffers.pieces[index]
		if piece.uvBuffer == 0 {
			piece.uvBuffer = functions.CreateBuffer()
		}
		pieceUVs := uvs
		if piece.vertices != nil {
			pieceUVs = fitting.Gather(uvs, 2, piece.vertices)
		}
		functions.BindBuffer(ArrayBuffer, piece.uvBuffer)
		functions.SetBufferData(ArrayBuffer, floatBytes(pieceUVs), StaticDraw)
	}
	buffers.hasUVs = true
}
