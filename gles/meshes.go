package gles

import (
	"slices"

	"github.com/akrck02/go-renderer/internal/fitting"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
)

// largestShortIndex is one past the largest index drawn with 16-bit indices: 65,535 itself is
// left alone, as OpenGL ES 3 and WebGL2 read it as the end of a strip.
const largestShortIndex = 0xFFFF

// meshBuffers is a mesh on the GPU, in the graphics context of the renderer that uploaded it.
type meshBuffers struct {
	// owner is the renderer that made the buffers. A phone destroys the graphics context when the
	// application goes to the background, and the window makes a new renderer when it comes back:
	// buffers of another renderer name nothing in its context, and are made again.
	owner *SceneRenderer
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
	buffers := renderer.uploadMesh(mesh, material)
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

// uploadMesh sends a mesh to the GPU the first time this renderer draws it, and again when it is
// Dirty; its UVs go too when it has them or is drawn with a texture.
func (renderer *SceneRenderer) uploadMesh(mesh *scene.Mesh, material *scene.Material) *meshBuffers {
	buffers, _ := mesh.GPU.(*meshBuffers)
	if buffers != nil && buffers.owner == renderer && !mesh.Dirty {
		if !buffers.hasUVs && sceneplan.IsTextured(material) {
			renderer.uploadUVs(buffers, sceneplan.UVsToDraw(mesh, material))
		}
		return buffers
	}
	if buffers == nil || buffers.owner != renderer {
		buffers = &meshBuffers{owner: renderer}
	}
	buffers.indexed = len(mesh.Indices) > 0
	renderer.uploadPieces(buffers, mesh, renderer.fitIndices(mesh, material))
	uvs := sceneplan.UVsToDraw(mesh, material)
	if uvs == nil && buffers.hasUVs {
		uvs = mesh.SurfaceUVs() // it was drawn textured before: its UVs must follow its new vertices
	}
	buffers.hasUVs = false
	if uvs != nil {
		renderer.uploadUVs(buffers, uvs)
	}
	mesh.GPU, mesh.Dirty = buffers, false
	return buffers
}

// fitIndices cuts a mesh into pieces when the device cannot read indices that number all its
// vertices (an OpenGL ES 2 GPU without OES_element_index_uint), and says so once; nil otherwise.
// A translucent mesh keeps its triangles' order, which changes how they blend.
func (renderer *SceneRenderer) fitIndices(mesh *scene.Mesh, material *scene.Material) []fitting.Piece {
	if !needsLargeIndices(mesh.Indices) || renderer.limits.ReadsLargeIndices {
		return nil
	}
	renderer.notices.reportOnce(MeshSplit)
	keepOrder := material != nil && sceneplan.IsTransparent(material)
	return fitting.Split(mesh.Indices, largestShortIndex, keepOrder)
}

// needsLargeIndices tells whether some index is past what 16-bit indices hold.
func needsLargeIndices(indices []uint32) bool {
	return len(indices) > 0 && slices.Max(indices) >= largestShortIndex
}

// uploadPieces fills the buffers of each piece: the whole mesh when there are no pieces.
func (renderer *SceneRenderer) uploadPieces(buffers *meshBuffers, mesh *scene.Mesh, pieces []fitting.Piece) {
	vertices := sceneplan.InterleaveVertices(mesh)
	if pieces == nil {
		piece := renderer.keepPieces(buffers, 1)
		piece[0].vertices = nil
		piece[0].count = sceneplan.ElementCount(mesh)
		renderer.fillPiece(&piece[0], vertices, mesh.Indices)
		return
	}
	kept := renderer.keepPieces(buffers, len(pieces))
	for index, piece := range pieces {
		kept[index].vertices = piece.Vertices
		kept[index].count = len(piece.Indices)
		renderer.fillPiece(&kept[index], gather(vertices, sceneplan.FloatsPerVertex, piece.Vertices), nil)
		renderer.fillShortIndices(&kept[index], piece.Indices)
	}
}

// keepPieces makes the mesh that many pieces long, reusing the pieces and buffers it had. Past
// the slice's length its capacity holds the pieces a larger upload made, or pieces with no
// buffers where append left room it never filled: those get theirs here.
func (renderer *SceneRenderer) keepPieces(buffers *meshBuffers, count int) []meshPiece {
	if count > cap(buffers.pieces) {
		buffers.pieces = append(buffers.pieces[:cap(buffers.pieces)], make([]meshPiece, count-cap(buffers.pieces))...)
	}
	buffers.pieces = buffers.pieces[:count]
	functions := renderer.functions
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
func (renderer *SceneRenderer) fillPiece(piece *meshPiece, vertices []float32, indices []uint32) {
	functions := renderer.functions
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
	renderer.fillShortIndices(piece, short)
}

// fillShortIndices sends a piece's 16-bit indices.
func (renderer *SceneRenderer) fillShortIndices(piece *meshPiece, indices []uint16) {
	piece.indexKind = UnsignedShort
	renderer.functions.BindBuffer(ElementArrayBuffer, piece.indexBuffer)
	renderer.functions.SetBufferData(ElementArrayBuffer, shortIndexBytes(indices), StaticDraw)
}

// uploadUVs fills each piece's UV buffer, making it the first time.
func (renderer *SceneRenderer) uploadUVs(buffers *meshBuffers, uvs []float32) {
	functions := renderer.functions
	for index := range buffers.pieces {
		piece := &buffers.pieces[index]
		if piece.uvBuffer == 0 {
			piece.uvBuffer = functions.CreateBuffer()
		}
		pieceUVs := uvs
		if piece.vertices != nil {
			pieceUVs = gather(uvs, 2, piece.vertices)
		}
		functions.BindBuffer(ArrayBuffer, piece.uvBuffer)
		functions.SetBufferData(ArrayBuffer, floatBytes(pieceUVs), StaticDraw)
	}
	buffers.hasUVs = true
}

// gather copies the values of some vertices, perVertex values each, in the order given.
func gather(values []float32, perVertex int, vertices []uint32) []float32 {
	gathered := make([]float32, 0, len(vertices)*perVertex)
	for _, vertex := range vertices {
		start := int(vertex) * perVertex
		gathered = append(gathered, values[start:start+perVertex]...)
	}
	return gathered
}
