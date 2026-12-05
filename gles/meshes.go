package gles

import (
	"slices"
	"weak"

	"github.com/akrck02/go-renderer/internal/fitting"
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
	limits    Limits   // what the device takes, as the renderer's overlay pass asked it
	notices   *notices // which tell, once, that a mesh was split
	self      weak.Pointer[meshStore]
}

func newMeshStore(functions Functions, limits Limits, told *notices) *meshStore {
	store := &meshStore{functions: functions, limits: limits, notices: told}
	store.self = weak.Make(store)
	return store
}

// meshOnContexts is a mesh's buffers in each graphics context that draws it (Mesh.GPU): usually
// one. Two renderers that both live (two canvases, a view and a small map) each find their own,
// instead of taking the other's for buffers of a lost context and making new ones every frame.
type meshOnContexts []*meshBuffers

// meshBuffers is a mesh on the GPU, in the graphics context of the store that uploaded it.
type meshBuffers struct {
	// owner is the store that made the buffers, held weakly. A phone destroys the graphics
	// context when the application goes to the background, and the window makes a new renderer
	// when it comes back: buffers of a store that is gone name nothing, and are dropped.
	owner weak.Pointer[meshStore]
	// stale is true when the mesh changed (Dirty) since these buffers were filled: the first
	// store to see Dirty clears it (ClearDirty), and marks every context's buffers stale.
	stale bool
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
	indexKind    Enum   // UnsignedShort, or UnsignedInt for a mesh whose indices need it
	// vertices are the mesh's vertices the piece holds, in its order; nil when it holds them all
	vertices []uint32
}

// drawMesh draws a mesh with a material, reading its UVs when the material is textured.
func (renderer *SceneRenderer) drawMesh(mesh *scene.Mesh, material *scene.Material) {
	buffers := renderer.meshes.upload(mesh, material)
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

// upload sends a mesh to the GPU the first time it is drawn in the store's context, and again when it is
// Dirty; its UVs go too when it has them or is drawn with a texture.
func (store *meshStore) upload(mesh *scene.Mesh, material *scene.Material) *meshBuffers {
	contexts := contextsOf(mesh)
	if len(*contexts) > 1 {
		contexts.dropGone() // a renderer replaced before a collection leaves its buffers here
	}
	buffers := contexts.of(store.self)
	if buffers != nil && !buffers.stale {
		if !buffers.hasUVs && sceneplan.IsTextured(material) {
			store.uploadUVs(buffers, sceneplan.UVsToDraw(mesh, material))
		}
		return buffers
	}
	if buffers == nil {
		buffers = &meshBuffers{owner: store.self}
		contexts.add(buffers)
	}
	buffers.stale = false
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

// contextsOf is the mesh's buffers in every context, made the first time; a mesh marked Dirty
// has them all marked stale, and its mark cleared and counted for other renderers' planners.
func contextsOf(mesh *scene.Mesh) *meshOnContexts {
	contexts, _ := mesh.GPU.(*meshOnContexts)
	if contexts == nil {
		contexts = &meshOnContexts{}
		mesh.GPU = contexts
	}
	if mesh.Dirty {
		for _, buffers := range *contexts {
			buffers.stale = true
		}
		mesh.ClearDirty()
	}
	return contexts
}

// of is the buffers of one store, or nil.
func (contexts meshOnContexts) of(owner weak.Pointer[meshStore]) *meshBuffers {
	for _, buffers := range contexts {
		if buffers.owner == owner {
			return buffers
		}
	}
	return nil
}

// add keeps a store's new buffers, dropping those of stores that are gone.
func (contexts *meshOnContexts) add(buffers *meshBuffers) {
	contexts.dropGone()
	*contexts = append(*contexts, buffers)
}

// dropGone forgets the buffers of stores that are gone, in place: it allocates nothing, so it
// can run on every draw of a mesh more than one context holds.
func (contexts *meshOnContexts) dropGone() {
	*contexts = slices.DeleteFunc(*contexts, func(kept *meshBuffers) bool { return kept.owner.Value() == nil })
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
	vertices := sceneplan.InterleaveVertices(mesh)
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
	short := make([]uint16, len(indices))
	for index, value := range indices {
		short[index] = uint16(value)
	}
	store.fillShortIndices(piece, short)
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
