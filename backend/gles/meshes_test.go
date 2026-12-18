package gles

import (
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint"
)

func TestMeshesAreUploadedOnce(test *testing.T) {
	fake := newRecorder()
	renderer := sceneRendererOn(test, fake)
	world := sample.Island()
	renderer.Draw(world, islandCamera(), 1280, 800)
	fake.forget()
	renderer.Draw(world, islandCamera(), 1280, 800)
	if uploads := fake.bufferUploads[ElementArrayBuffer]; uploads != 0 {
		test.Fatalf("index uploads on the second frame = %d, want 0", uploads)
	}
	if len(fake.draws) == 0 {
		test.Fatal("the second frame drew nothing")
	}
}

func TestADirtyMeshIsUploadedAgain(test *testing.T) {
	fake := newRecorder()
	renderer := sceneRendererOn(test, fake)
	world := sample.Island()
	renderer.Draw(world, islandCamera(), 1280, 800)
	world.Nodes[0].Mesh.Dirty = true
	fake.forget()
	renderer.Draw(world, islandCamera(), 1280, 800)
	if fake.bufferUploads[ElementArrayBuffer] != 1 {
		test.Fatalf("index uploads = %d, want the changed mesh once", fake.bufferUploads[ElementArrayBuffer])
	}
}

func TestANewRendererUploadsTheMeshesAgain(test *testing.T) {
	world := sample.Island()
	first := sceneRendererOn(test, newRecorder())
	first.Draw(world, islandCamera(), 1280, 800)
	// a phone came back from the background: a new graphics context, a new renderer
	fake := newRecorder()
	second := sceneRendererOn(test, fake)
	second.Draw(world, islandCamera(), 1280, 800)
	if fake.bufferUploads[ElementArrayBuffer] == 0 {
		test.Fatal("the new renderer drew the ground with the old context's buffers")
	}
}

// indexTypeRecorder records the type of the indices each indexed draw reads.
type indexTypeRecorder struct {
	*recorder
	kinds []Enum
}

func (fake *indexTypeRecorder) DrawElements(mode Enum, count int, kind Enum, offset int) {
	fake.kinds = append(fake.kinds, kind)
	fake.recorder.DrawElements(mode, count, kind, offset)
}

// unsignedShort is GL_UNSIGNED_SHORT, the only index type every OpenGL ES 2 GPU reads.
const unsignedShort Enum = 0x1403

// OpenGL ES 2 reads 32-bit indices only with OES_element_index_uint, which some ES 2 GPUs lack (the
// Mali-400): a mesh small enough for 16-bit indices must be drawn with them there.
func TestASmallMeshIsDrawnWithIndicesEveryES2GPUReads(test *testing.T) {
	fake := &indexTypeRecorder{recorder: newRecorder()}
	renderer := sceneRendererOn(test, fake)
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{}, nil)}
	renderer.Draw(world, lens, 640, 480)
	if len(fake.kinds) == 0 {
		test.Fatal("the triangle was not drawn with indices")
	}
	for _, kind := range fake.kinds {
		if kind != unsignedShort {
			test.Fatalf("a three-vertex mesh was drawn with indices of type %#x, want GL_UNSIGNED_SHORT", kind)
		}
	}
}

// elementRecorder keeps every index buffer sent and the index type of every indexed draw.
type elementRecorder struct {
	*recorder
	indexBuffers [][]byte
	kinds        map[Enum]bool
}

func (fake *elementRecorder) SetBufferData(target Enum, data []byte, usage Enum) {
	if target == ElementArrayBuffer {
		fake.indexBuffers = append(fake.indexBuffers, append([]byte(nil), data...))
	}
	fake.recorder.SetBufferData(target, data, usage)
}

func (fake *elementRecorder) DrawElements(mode Enum, count int, kind Enum, offset int) {
	fake.kinds[kind] = true
	fake.recorder.DrawElements(mode, count, kind, offset)
}

// largestIndex is the largest index sent in any index buffer, read as the draws' type.
func (fake *elementRecorder) largestIndex(test *testing.T) uint32 {
	test.Helper()
	if len(fake.kinds) != 1 {
		test.Fatalf("the draws used %d index types, want one", len(fake.kinds))
	}
	size := 4
	if fake.kinds[unsignedShort] {
		size = 2
	}
	var largest uint32
	for _, buffer := range fake.indexBuffers {
		for at := 0; at+size <= len(buffer); at += size {
			index := uint32(binary.LittleEndian.Uint16(buffer[at:]))
			if size == 4 {
				index = binary.LittleEndian.Uint32(buffer[at:])
			}
			largest = max(largest, index)
		}
	}
	return largest
}

// gridMesh is a flat square of side × side vertices, two triangles a cell.
func gridMesh(side int) *scene.Mesh {
	mesh := &scene.Mesh{}
	for row := range side {
		for column := range side {
			mesh.Positions = append(mesh.Positions, float32(column)/float32(side), 0, float32(row)/float32(side))
			mesh.Normals = append(mesh.Normals, 0, 1, 0)
		}
	}
	for row := range side - 1 {
		for column := range side - 1 {
			corner := uint32(row*side + column)
			mesh.Indices = append(mesh.Indices, corner, corner+1, corner+uint32(side), corner+1, corner+uint32(side)+1, corner+uint32(side))
		}
	}
	return mesh
}

// aForest is a thousand copies of a hundred-vertex mesh close together, in view of lens: merged,
// a hundred thousand vertices.
func aForest() (*scene.Scene, viewpoint.Lens) {
	const copies, perRow = 1000, 40
	instances := &scene.Instances{}
	for copy := range copies {
		offset := graphics.Vector{float32(copy%perRow) * 0.2, 0, float32(copy/perRow) * 0.2, 0}
		instances.Transforms = append(instances.Transforms, graphics.Translate(offset))
	}
	world := scene.New()
	world.Nodes = []*scene.Node{{Name: "forest", Mesh: gridMesh(10), Instances: instances}}
	lens := viewpoint.Lens{Position: graphics.Vector{4, 20, 15, 1}, Target: graphics.Vector{4, 0, 2.5, 1},
		Up: graphics.Vector{0, 1, 0, 0}, FieldOfViewRadians: 1.2, Near: 0.1, Far: 200}
	return world, lens
}

// A device without large indices reads indices below 65,535 only, and a merged batch is the
// planner's own mesh: the plan caps it at 65,535 vertices so it never needs splitting. Today a
// thousand merged copies of a hundred-vertex mesh are one mesh of a hundred thousand.
func TestEveryIndexOfAMergedBatchFitsInSixteenBits(test *testing.T) {
	fake := &elementRecorder{recorder: newRecorder(), kinds: map[Enum]bool{}}
	renderer := sceneRendererOn(test, fake)
	world, lens := aForest()
	renderer.Draw(world, lens, 640, 480)
	if len(fake.indexBuffers) == 0 {
		test.Fatal("the forest sent no indices")
	}
	if largest := fake.largestIndex(test); largest >= math.MaxUint16 {
		test.Errorf("an index buffer holds index %d; every index must stay below %d", largest, math.MaxUint16)
	}
}

// What a renderer uploads is fitted to the Limits its device answered when the renderer was
// made.

// smallDevice is an OpenGL ES 2 GPU without OES_element_index_uint and with small textures.
var smallDevice = Limits{LargestTextureSide: 64, ReadsLargeIndices: false}

// pieceRecorder keeps each indexed draw's index type and count, and every index buffer sent.
type pieceRecorder struct {
	*recorder
	kinds        []Enum
	counts       []int
	indexBuffers [][]byte
}

func (fake *pieceRecorder) SetBufferData(target Enum, data []byte, usage Enum) {
	if target == ElementArrayBuffer {
		fake.indexBuffers = append(fake.indexBuffers, append([]byte(nil), data...))
	}
	fake.recorder.SetBufferData(target, data, usage)
}

func (fake *pieceRecorder) DrawElements(mode Enum, count int, kind Enum, offset int) {
	fake.kinds = append(fake.kinds, kind)
	fake.counts = append(fake.counts, count)
	fake.recorder.DrawElements(mode, count, kind, offset)
}

// newFittedScene is a renderer on a device with these limits, and the notices it reports.
func newFittedScene(test *testing.T, limits Limits) (*pieceRecorder, *SceneRenderer, *[]error) {
	test.Helper()
	fake := &pieceRecorder{recorder: newRecorder()}
	fake.limits = limits
	renderer := sceneRendererOn(test, fake)
	reported := &[]error{}
	renderer.quads.painter.Warn = func(problem error) { *reported = append(*reported, problem) }
	return fake, renderer, reported
}

// largeGrid is a node of a grid of 300 × 300 vertices (90,000: past 16-bit indices), in view of
// newTexturedScene's lens, with its triangles in a shuffled order.
func largeGrid(material *scene.Material) *scene.Node {
	mesh := gridMesh(300)
	triangles := len(mesh.Indices) / 3
	shuffle := rand.New(rand.NewPCG(1, 2))
	shuffle.Shuffle(triangles, func(first, second int) {
		for corner := range 3 {
			mesh.Indices[3*first+corner], mesh.Indices[3*second+corner] = mesh.Indices[3*second+corner], mesh.Indices[3*first+corner]
		}
	})
	mesh.Material = material
	return &scene.Node{Transform: graphics.Identity(), Mesh: mesh}
}

// drawnTriangles reads the triangles a mesh was drawn with, back in the mesh's own vertex
// numbers, piece after piece; a mesh drawn whole has one piece whose numbers are the mesh's own.
func drawnTriangles(test *testing.T, fake *pieceRecorder, mesh *scene.Mesh) []uint32 {
	test.Helper()
	buffers := onlyBuffersOf(test, mesh)
	if len(fake.indexBuffers) != len(buffers.pieces) {
		test.Fatalf("%d index buffers sent for %d pieces", len(fake.indexBuffers), len(buffers.pieces))
	}
	var triangles []uint32
	for index, piece := range buffers.pieces {
		for at := 0; at+2 <= len(fake.indexBuffers[index]); at += 2 {
			vertex := uint32(binary.LittleEndian.Uint16(fake.indexBuffers[index][at:]))
			if piece.vertices != nil {
				vertex = piece.vertices[vertex]
			}
			triangles = append(triangles, vertex)
		}
	}
	return triangles
}

// On an ES 2 GPU that reads only 16-bit indices, a mesh of 90,000 vertices is drawn in pieces
// whose indices fit: every triangle once, no piece past 65,535 vertices, and no piece uploading
// more than three vertices a triangle. The program hears of it once.
func TestAMeshTooLargeForTheDevicesIndicesIsDrawnInPiecesThatFit(test *testing.T) {
	fake, renderer, reported := newFittedScene(test, smallDevice)
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	world.Nodes = []*scene.Node{largeGrid(&scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}})}
	mesh := world.Nodes[0].Mesh
	renderer.Draw(world, lens, 640, 480)
	renderer.Draw(world, lens, 640, 480)
	if len(fake.kinds) < 4 || slices.ContainsFunc(fake.kinds, func(kind Enum) bool { return kind != UnsignedShort }) {
		test.Fatalf("two frames of the split mesh drew with index types %#x, want 16-bit pieces", fake.kinds[:min(len(fake.kinds), 8)])
	}
	triangles := drawnTriangles(test, fake, mesh)
	if !slices.Equal(sortedTriangles(triangles), sortedTriangles(mesh.Indices)) {
		test.Fatal("the pieces do not hold every triangle of the mesh exactly once")
	}
	for _, piece := range onlyBuffersOf(test, mesh).pieces {
		if len(piece.vertices) > largestShortIndex || len(piece.vertices) > piece.count {
			test.Errorf("a piece of %d indices uploads %d vertices", piece.count, len(piece.vertices))
		}
	}
	if !slices.Equal(*reported, []error{MeshSplit}) {
		test.Errorf("the program was told %q, want the split once", *reported)
	}
}

// sortedTriangles lists triangles in a fixed order, each with its corners from the lowest, so two
// lists holding the same triangles compare equal.
func sortedTriangles(indices []uint32) [][3]uint32 {
	var triangles [][3]uint32
	for at := 0; at+3 <= len(indices); at += 3 {
		corners := [3]uint32(indices[at : at+3])
		lowest := slices.Index(corners[:], slices.Min(corners[:]))
		triangles = append(triangles, [3]uint32{corners[lowest], corners[(lowest+1)%3], corners[(lowest+2)%3]})
	}
	slices.SortFunc(triangles, func(first, second [3]uint32) int { return slices.Compare(first[:], second[:]) })
	return triangles
}

// A translucent mesh blends in the order its triangles are drawn, so splitting it never reorders
// them, even when another order would upload fewer vertices.
func TestASplitTranslucentMeshKeepsItsTrianglesOrder(test *testing.T) {
	fake, renderer, _ := newFittedScene(test, smallDevice)
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	world.Nodes = []*scene.Node{largeGrid(&scene.Material{BaseColor: graphics.Vector{1, 1, 1, 0.5}, Transparent: true})}
	renderer.Draw(world, lens, 640, 480)
	if !slices.Equal(drawnTriangles(test, fake, world.Nodes[0].Mesh), world.Nodes[0].Mesh.Indices) {
		test.Error("the translucent mesh's triangles were drawn in another order than its own")
	}
}

// A device that reads 32-bit indices draws the same mesh whole, in one call.
func TestAMeshPastSixteenBitsIsDrawnWholeWhereTheDeviceReadsLargeIndices(test *testing.T) {
	fake, renderer, reported := newFittedScene(test, unlimited)
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	world.Nodes = []*scene.Node{largeGrid(&scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}})}
	renderer.Draw(world, lens, 640, 480)
	if !slices.Equal(fake.kinds, []Enum{UnsignedInt}) || fake.counts[0] != len(world.Nodes[0].Mesh.Indices) {
		test.Errorf("drawn with index types %#x and counts %v, want the whole mesh in one 32-bit draw", fake.kinds, fake.counts)
	}
	if len(*reported) != 0 {
		test.Errorf("the program was told %q, with nothing fitted", *reported)
	}
}

// Fitting costs only at upload: a second unchanged frame of a split mesh and a shrunk picture
// allocates nothing.
func TestAnUnchangedFrameOfFittedMeshesAndPicturesAllocatesNothing(test *testing.T) {
	fake := quietRecorder{newRecorder()}
	fake.limits = smallDevice
	renderer := sceneRendererOn(test, fake)
	renderer.quads.painter.Warn = func(error) {}
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	picture := &scene.Texture{Picture: draw2d.NewBlankImage(256, 256)}
	world.Nodes = []*scene.Node{largeGrid(&scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}}),
		triangle(&scene.Material{Texture: picture}, []float32{0, 0, 1, 0, 0, 1})}
	renderer.Draw(world, lens, 640, 480)
	renderer.Draw(world, lens, 640, 480)
	allocations := testing.AllocsPerRun(1, func() {
		for range framesCounted {
			renderer.Draw(world, lens, 640, 480)
		}
	})
	if allocations != 0 {
		test.Errorf("%d unchanged frames allocated %v times", framesCounted, allocations)
	}
}

// gridOfVertices is a grid mesh of exactly count vertices (count at most 256 × 256): the grid of
// 256 × 256 without the vertices past count and the triangles that use them.
func gridOfVertices(count int) *scene.Mesh {
	mesh := gridMesh(256)
	mesh.Positions, mesh.Normals = mesh.Positions[:3*count], mesh.Normals[:3*count]
	var kept []uint32
	for at := 0; at < len(mesh.Indices); at += 3 {
		corners := mesh.Indices[at : at+3]
		if slices.Max(corners) < uint32(count) {
			kept = append(kept, corners...)
		}
	}
	mesh.Indices = kept
	return mesh
}

// drawOneMesh draws a world holding only this mesh, white, and forgets the draws before it.
func drawOneMesh(fake *pieceRecorder, renderer *SceneRenderer, mesh *scene.Mesh) {
	fake.kinds, fake.counts, fake.indexBuffers = nil, nil, nil
	lens := viewpoint.Lens{Position: graphics.Vector{0, 5, 5, 1}, Up: graphics.Vector{0, 1, 0, 0}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
	if mesh.Material == nil {
		mesh.Material = &scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}}
	}
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh}}
	renderer.Draw(world, lens, 640, 480)
}

// 65,535 vertices number 0 to 65,534, all below the strip-ending 65,535: 16-bit, whole, on any
// device. One more vertex needs 65,535 itself: 32-bit where the device reads it, pieces otherwise.
func TestSixteenBitIndicesEndAtSixtyFiveThousandFiveHundredAndThirtyFiveVertices(test *testing.T) {
	cases := []struct {
		name     string
		vertices int
		limits   Limits
		kinds    []Enum
		told     int
	}{
		{"65,535 on a large device", 65535, unlimited, []Enum{UnsignedShort}, 0},
		{"65,536 on a large device", 65536, unlimited, []Enum{UnsignedInt}, 0},
		{"65,535 on a small device", 65535, smallDevice, []Enum{UnsignedShort}, 0},
		{"65,536 on a small device", 65536, smallDevice, []Enum{UnsignedShort, UnsignedShort}, 1},
	}
	for _, each := range cases {
		test.Run(each.name, func(test *testing.T) {
			fake, renderer, reported := newFittedScene(test, each.limits)
			mesh := gridOfVertices(each.vertices)
			drawOneMesh(fake, renderer, mesh)
			if !slices.Equal(fake.kinds, each.kinds) {
				test.Errorf("drawn with index types %#x, want %#x", fake.kinds, each.kinds)
			}
			if len(*reported) != each.told {
				test.Errorf("the program was told %q", *reported)
			}
			if each.kinds[0] == UnsignedShort && len(each.kinds) > 1 {
				if !slices.Equal(sortedTriangles(drawnTriangles(test, fake, mesh)), sortedTriangles(mesh.Indices)) {
					test.Error("the pieces do not hold every triangle once")
				}
			}
		})
	}
}

// A mesh changed after it was uploaded is fitted again: one that grows past 16 bits on a small
// device is drawn in pieces, back whole when it shrinks, and in pieces again, every triangle
// once each time, into the buffers it already had.
func TestAMeshThatGrowsAndShrinksIsFittedAgainIntoTheBuffersItHad(test *testing.T) {
	fake, renderer, reported := newFittedScene(test, smallDevice)
	mesh := gridMesh(10)
	drawOneMesh(fake, renderer, mesh)
	buffersAt := func() uint32 { return fake.nextHandle }
	sizes := []int{300, 10, 300, 200}
	var handlesAfterFirstGrowth uint32
	for step, side := range sizes {
		grown := gridMesh(side)
		mesh.Positions, mesh.Normals, mesh.Indices, mesh.Dirty = grown.Positions, grown.Normals, grown.Indices, true
		drawOneMesh(fake, renderer, mesh)
		if slices.ContainsFunc(fake.kinds, func(kind Enum) bool { return kind != UnsignedShort }) {
			test.Fatalf("step %d (side %d): drawn with index types %#x", step, side, fake.kinds)
		}
		if !slices.Equal(sortedTriangles(drawnTriangles(test, fake, mesh)), sortedTriangles(mesh.Indices)) {
			test.Fatalf("step %d (side %d): the drawn triangles are not the mesh's", step, side)
		}
		if step == 0 {
			handlesAfterFirstGrowth = buffersAt()
		}
	}
	if buffersAt() != handlesAfterFirstGrowth {
		test.Errorf("growing again made %d new handles; the spare pieces' buffers were kept for it", buffersAt()-handlesAfterFirstGrowth)
	}
	if len(*reported) != 1 {
		test.Errorf("the program was told %q, want the split once", *reported)
	}
}

// On a device that reads large indices, a mesh grown past 16 bits switches to 32-bit indices,
// and back to 16 bits when it shrinks.
func TestAMeshGrownPastSixteenBitsSwitchesItsIndexType(test *testing.T) {
	fake, renderer, _ := newFittedScene(test, unlimited)
	mesh := gridOfVertices(65535)
	drawOneMesh(fake, renderer, mesh)
	for _, change := range []struct {
		vertices int
		kind     Enum
	}{{65536, UnsignedInt}, {65535, UnsignedShort}} {
		grown := gridOfVertices(change.vertices)
		mesh.Positions, mesh.Normals, mesh.Indices, mesh.Dirty = grown.Positions, grown.Normals, grown.Indices, true
		drawOneMesh(fake, renderer, mesh)
		if !slices.Equal(fake.kinds, []Enum{change.kind}) || fake.counts[0] != len(mesh.Indices) {
			test.Errorf("%d vertices drawn with %#x, counts %v; want one draw of %#x", change.vertices, fake.kinds, fake.counts, change.kind)
		}
	}
}

// uvRecorder keeps the last data sent to each buffer.
type uvRecorder struct {
	*pieceRecorder
	bound Buffer
	data  map[Buffer][]byte
}

func (fake *uvRecorder) BindBuffer(target Enum, buffer Buffer) {
	if target == ArrayBuffer {
		fake.bound = buffer
	}
	fake.pieceRecorder.BindBuffer(target, buffer)
}

func (fake *uvRecorder) SetBufferData(target Enum, data []byte, usage Enum) {
	if target == ArrayBuffer {
		fake.data[fake.bound] = append([]byte(nil), data...)
	}
	fake.pieceRecorder.SetBufferData(target, data, usage)
}

// A textured mesh split into pieces, then changed into more pieces, gives every piece the UVs of
// its own vertices: a piece reused from before must not keep the old ones.
func TestEveryPieceOfAChangedSplitMeshReadsItsOwnVerticesUVs(test *testing.T) {
	pieces := &pieceRecorder{recorder: newRecorder()}
	pieces.limits = smallDevice
	fake := &uvRecorder{pieceRecorder: pieces, data: map[Buffer][]byte{}}
	renderer := sceneRendererOn(test, fake)
	renderer.quads.painter.Warn = func(error) {}
	texture := &scene.Texture{Picture: draw2d.NewBlankImage(8, 8)}
	mesh := gridMesh(260)
	mesh.Material = &scene.Material{Texture: texture}
	withUVs := func(mesh *scene.Mesh) {
		mesh.UVs = make([]float32, 0, 2*mesh.VertexCount())
		for vertex := range mesh.VertexCount() {
			mesh.UVs = append(mesh.UVs, float32(vertex), -float32(vertex))
		}
	}
	withUVs(mesh)
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh}}
	renderer.Draw(world, lens, 640, 480)
	grown := gridMesh(330)
	mesh.Positions, mesh.Normals, mesh.Indices, mesh.Dirty = grown.Positions, grown.Normals, grown.Indices, true
	withUVs(mesh)
	renderer.Draw(world, lens, 640, 480)
	for index, piece := range onlyBuffersOf(test, mesh).pieces {
		uvs := fake.data[piece.uvBuffer]
		if len(uvs) != 8*len(piece.vertices) {
			test.Fatalf("piece %d holds %d vertices and %d bytes of UVs", index, len(piece.vertices), len(uvs))
		}
		for at, vertex := range piece.vertices {
			if got := floatAt(uvs, 2*at); got != float32(vertex) {
				test.Fatalf("piece %d, vertex %d reads the UV of vertex %v", index, vertex, got)
			}
		}
	}
}

func floatAt(data []byte, index int) float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(data[4*index:]))
}

// A split mesh that grows into more pieces than it ever had makes buffers for the new ones:
// growing from three pieces to four reaches a slot that append reserved but never filled.
func TestAMeshGrowingIntoMorePiecesMakesBuffersForThem(test *testing.T) {
	fake, renderer, _ := newFittedScene(test, smallDevice)
	mesh := gridMesh(400)
	drawOneMesh(fake, renderer, mesh)
	for _, side := range []int{470, 600} {
		grown := gridMesh(side)
		mesh.Positions, mesh.Normals, mesh.Indices, mesh.Dirty = grown.Positions, grown.Normals, grown.Indices, true
		drawOneMesh(fake, renderer, mesh)
		for index, piece := range onlyBuffersOf(test, mesh).pieces {
			if piece.vertexBuffer == 0 || piece.indexBuffer == 0 {
				test.Fatalf("grown to a side of %d, piece %d has vertex buffer %d and index buffer %d", side, index, piece.vertexBuffer, piece.indexBuffer)
			}
		}
	}
}

// Growing, shrinking and growing past any earlier number of pieces, every piece drawn has its
// buffers, and buffers are made only for pieces past the most the mesh ever had.
func TestASplitMeshGrowingAndShrinkingInTurnMakesBuffersOnlyForNewPieces(test *testing.T) {
	fake, renderer, _ := newFittedScene(test, smallDevice)
	mesh := gridMesh(10)
	drawOneMesh(fake, renderer, mesh)
	most := 1 // the small grid is drawn whole, one piece
	for _, side := range []int{300, 10, 470, 200, 600, 330} {
		handles := fake.nextHandle
		grown := gridMesh(side)
		mesh.Positions, mesh.Normals, mesh.Indices, mesh.Dirty = grown.Positions, grown.Normals, grown.Indices, true
		drawOneMesh(fake, renderer, mesh)
		pieces := onlyBuffersOf(test, mesh).pieces
		for index, piece := range pieces {
			if piece.vertexBuffer == 0 || piece.indexBuffer == 0 {
				test.Fatalf("side %d: piece %d has no buffers", side, index)
			}
		}
		if made, want := int(fake.nextHandle-handles), 2*max(len(pieces)-most, 0); made != want {
			test.Errorf("side %d: %d pieces made %d handles, want %d", side, len(pieces), made, want)
		}
		most = max(most, len(pieces))
	}
}

// busyCleanups and busyCleanupTime stand for a loaded machine: other objects' cleanups that keep
// the collector's cleanup goroutines busy for a while (3.2 s, 64 times the 50 ms the tests once
// waited), as a shared CI runner's load does.
const busyCleanups, busyCleanupTime = 32, 100 * time.Millisecond

// keepCleanupsBusy queues cleanups that take busyCleanupTime each and lets the collector find them.
func keepCleanupsBusy() {
	for range busyCleanups {
		object := new([64]byte)
		runtime.AddCleanup(object, func(int) { time.Sleep(busyCleanupTime) }, 0)
	}
	runtime.GC()
}

// replacedMeshesLeft replaces a mesh again and again, waits as TestAMeshLetGoOfLeavesNothingOnTheGPU
// does, and returns how many more objects the context holds than with the first mesh.
func replacedMeshesLeft(test *testing.T, beforeWaiting func()) int {
	const replacements, spare = 50, 8
	collectortest.Settle(test)
	counter := &objectCounter{vertexArrayModel: &vertexArrayModel{vertexModel: newVertexModel()}}
	renderer := sceneRendererOn(test, counter)
	world := scene.New()
	_, _, lens := newTexturedScene(test)
	world.Nodes = []*scene.Node{triangle(&scene.Material{}, nil)}
	renderer.Draw(world, lens, 640, 480)
	before := counter.liveObjects()
	for range replacements {
		world.Nodes = []*scene.Node{triangle(&scene.Material{}, nil)}
		renderer.Draw(world, lens, 640, 480)
	}
	for range plannerLetsGoAfterFrames {
		renderer.Draw(world, lens, 640, 480)
	}
	beforeWaiting()
	collectortest.WaitFor(func() bool { return counter.liveObjects()-before <= spare },
		func() { renderer.Draw(world, lens, 640, 480) })
	return counter.liveObjects() - before
}

// The GPU-release tests waited for the collector through a fixed budget of real time (fifty
// collections a millisecond apart). On a loaded machine the cleanups came later than that, and
// the test failed though nothing leaked. They now wait for what they expect, up to
// collectortest.Deadline.
func TestWaitingForReleasedMeshesDoesNotDependOnTheMachinesLoad(test *testing.T) {
	const spare = 8
	if grown := replacedMeshesLeft(test, keepCleanupsBusy); grown > spare {
		test.Errorf("with the cleanups busy the context still holds %d more objects after the wait, want at most %d", grown, spare)
	}
}

// objectCounter is a context with vertex array objects that counts the buffers and vertex array
// objects made and deleted (Functions.DeleteBuffer, VertexArrays.DeleteVertexArray).
type objectCounter struct {
	*vertexArrayModel
	buffersMade, buffersDeleted int
	arraysDeleted               int
}

func (counter *objectCounter) CreateBuffer() Buffer {
	counter.buffersMade++
	return counter.vertexArrayModel.CreateBuffer()
}

func (counter *objectCounter) DeleteBuffer(Buffer)           { counter.buffersDeleted++ }
func (counter *objectCounter) DeleteVertexArray(VertexArray) { counter.arraysDeleted++ }

// liveObjects is how many buffers and vertex array objects the context still holds.
func (counter *objectCounter) liveObjects() int {
	return counter.buffersMade - counter.buffersDeleted + int(counter.made) - counter.arraysDeleted
}

// plannerLetsGoAfterFrames is past two of the planner's sweeps (sceneplan's framesBetweenSweeps,
// 60), after which it holds no mesh the frames no longer draw; collectionAttempts is how many
// collections a goroutine runs while frames draw (the waits themselves use collectortest).
const plannerLetsGoAfterFrames, collectionAttempts = 2*60 + 2, 50

// A program that replaces a mesh again and again, as one that builds its terrain anew or loads
// one model after another does, keeps on the GPU only what the meshes it still draws need: the
// buffers and vertex array object of a mesh it let go of are deleted once the mesh is collected.
// Before, nothing deleted them: each replaced mesh left its vertex, index and UV buffers and,
// since 7422570, its vertex array object, for as long as the context lived. In a page, WebGL's
// object table kept each one from JavaScript's collector too.
func TestAMeshLetGoOfLeavesNothingOnTheGPU(test *testing.T) {
	const replacements, spare = 50, 8
	collectortest.Settle(test) // cleanups left by earlier tests do not eat into this one's wait
	counter := &objectCounter{vertexArrayModel: &vertexArrayModel{vertexModel: newVertexModel()}}
	renderer := sceneRendererOn(test, counter)
	world := scene.New()
	_, _, lens := newTexturedScene(test)
	world.Nodes = []*scene.Node{triangle(&scene.Material{}, nil)}
	renderer.Draw(world, lens, 640, 480)
	before := counter.liveObjects()
	for range replacements {
		world.Nodes = []*scene.Node{triangle(&scene.Material{}, nil)}
		renderer.Draw(world, lens, 640, 480)
	}
	// the planner lets go of a mesh it no longer meets one to two seconds later (sceneplan's
	// framesBetweenSweeps), and the collector frees it on a goroutine of its own, some time after
	for range plannerLetsGoAfterFrames {
		renderer.Draw(world, lens, 640, 480)
	}
	collectortest.WaitFor(func() bool { return counter.liveObjects()-before <= spare },
		func() { renderer.Draw(world, lens, 640, 480) }) // a frame after the collection lets the GPU's objects go
	if grown := counter.liveObjects() - before; grown > spare {
		test.Errorf("after %d meshes were replaced the context holds %d more objects than with the first, want at most %d", replacements, grown, spare)
	}
}

// Mesh.GPU is the backends' to write ("backend handle"), but it is an exported field of a struct a
// program may copy: a variant made from a mesh already drawn (variant := *mesh, a new shape or
// material) carries the original's handles and version. The renderer then finds buffers for the
// variant that hold the original's shape and uploads nothing, so the variant is drawn as the
// original. A mesh the renderer has never drawn is uploaded, whatever it was copied from.
func TestAVariantCopiedFromADrawnMeshIsUploadedWithItsOwnShape(test *testing.T) {
	fake := newRecorder()
	renderer := sceneRendererOn(test, fake)
	world, lens := markedFloor()
	renderer.Draw(world, lens, 640, 480)
	variant := *world.Nodes[0].Mesh
	variant.Positions = []float32{-5, 0, -5, -5, 0, 5, 5, 0, 5}
	variant.Indices = []uint32{0, 1, 2}
	world.Nodes = append(world.Nodes, &scene.Node{Name: "variant", Mesh: &variant})
	fake.forget()
	renderer.Draw(world, lens, 640, 480)
	if uploads := fake.bufferUploads[ElementArrayBuffer]; uploads != 1 {
		test.Errorf("index uploads = %d on the frame the variant first appears, want its own once", uploads)
	}
}

// bufferCounter counts the buffers a context made.
type bufferCounter struct {
	*recorder
	made int
}

func (fake *bufferCounter) CreateBuffer() Buffer {
	fake.made++
	return fake.recorder.CreateBuffer()
}

// Two live renderers drawing the same scene frame after frame make each mesh's buffers once, in
// each context: a mesh remembers one renderer's buffers (Mesh.GPU), so the other takes it for a
// mesh from a lost context and makes new ones, every frame, never deleting the old.
func TestTwoLiveRenderersOfOneSceneMakeEachMeshsBuffersOnce(test *testing.T) {
	contexts := []*bufferCounter{{recorder: newRecorder()}, {recorder: newRecorder()}}
	var renderers []*SceneRenderer
	for _, context := range contexts {
		renderers = append(renderers, sceneRendererOn(test, context))
	}
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: gridMesh(10)}}
	world.Nodes[0].Mesh.Material = &scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}}
	for range 2 {
		for _, renderer := range renderers {
			renderer.Draw(world, lens, 640, 480)
		}
	}
	before := []int{contexts[0].made, contexts[1].made}
	for range 10 {
		for _, renderer := range renderers {
			renderer.Draw(world, lens, 640, 480)
		}
	}
	for index, context := range contexts {
		if made := context.made - before[index]; made != 0 {
			test.Errorf("context %d made %d buffers in ten frames of an unchanged scene", index, made)
		}
	}
}

// A mesh changed (Dirty) while two renderers draw it is sent again to both contexts: the first
// renderer to see the mark must not leave the other drawing the old vertices.
func TestAChangedMeshIsSentAgainToEveryLiveRenderer(test *testing.T) {
	fakes := []*recorder{newRecorder(), newRecorder()}
	var renderers []*SceneRenderer
	for _, fake := range fakes {
		renderers = append(renderers, sceneRendererOn(test, fake))
	}
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	mesh := gridMesh(10)
	mesh.Material = &scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}}
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh}}
	for _, renderer := range renderers {
		renderer.Draw(world, lens, 640, 480)
	}
	before := []int{fakes[0].bufferUploads[ElementArrayBuffer], fakes[1].bufferUploads[ElementArrayBuffer]}
	mesh.Dirty = true
	for _, renderer := range renderers {
		renderer.Draw(world, lens, 640, 480)
	}
	for index, fake := range fakes {
		if fake.bufferUploads[ElementArrayBuffer] == before[index] {
			test.Errorf("renderer %d did not send the changed mesh again", index)
		}
	}
}

// A renderer that is gone (its context lost, a new one made) leaves its buffers behind only until
// another renderer draws the mesh: a mesh does not collect one set of buffers per lost context.
func TestAGoneRenderersBuffersAreDroppedFromTheMesh(test *testing.T) {
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	mesh := gridMesh(10)
	mesh.Material = &scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}}
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh}}
	for range 3 {
		renderer := sceneRendererOn(test, newRecorder())
		renderer.Draw(world, lens, 640, 480)
		runtime.GC() // the renderer is no longer reachable: its store's weak pointer clears
	}
	if contexts := handles.Kept[meshStore, *meshBuffers](&mesh.GPU); len(*contexts) != 1 {
		test.Errorf("the mesh keeps buffers for %d contexts, want only the last one", len(*contexts))
	}
}

// onlyBuffersOf is a mesh's buffers in the one context that drew it.
func onlyBuffersOf(test *testing.T, mesh *scene.Mesh) *meshBuffers {
	test.Helper()
	contexts := handles.Kept[meshStore, *meshBuffers](&mesh.GPU)
	if contexts == nil || len(*contexts) != 1 {
		test.Fatalf("the mesh is on %v contexts, want one", contexts)
	}
	return (*contexts)[0].Handle
}

// newCountedRenderer is a renderer whose context counts the buffers it makes.
func newCountedRenderer(test *testing.T) (*SceneRenderer, *bufferCounter) {
	test.Helper()
	context := &bufferCounter{recorder: newRecorder()}
	renderer := sceneRendererOn(test, context)
	return renderer, context
}

// oneMeshScene is a scene of one white grid mesh.
func oneMeshScene() (*scene.Scene, *scene.Mesh) {
	world := scene.New()
	mesh := gridMesh(10)
	mesh.Material = &scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}}
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh}}
	return world, mesh
}

// A renderer that keeps drawing while others come, draw the same mesh and are collected makes
// no buffers again, and each newcomer makes its own: a new store, even at a reused address, never
// takes a gone store's buffers for its own.
func TestRenderersComingAndGoingLeaveTheSurvivorsBuffersAlone(test *testing.T) {
	_, _, lens := newTexturedScene(test)
	world, _ := oneMeshScene()
	survivor, survivorContext := newCountedRenderer(test)
	survivor.Draw(world, lens, 640, 480)
	before := survivorContext.made
	for range 20 {
		visitor, visitorContext := newCountedRenderer(test)
		visitor.Draw(world, lens, 640, 480)
		if visitorContext.made == 0 {
			test.Fatal("a new renderer drew the mesh with buffers it did not make")
		}
		runtime.GC()
		survivor.Draw(world, lens, 640, 480)
	}
	if made := survivorContext.made - before; made != 0 {
		test.Errorf("the surviving renderer made %d buffers again while others came and went", made)
	}
}

// A changed mesh is sent again to a renderer that did not draw it while it changed: the mark the
// first renderer cleared is not lost to one that draws the mesh frames later.
func TestAMeshChangedWhileARendererPausedIsSentAgainWhenItDraws(test *testing.T) {
	_, _, lens := newTexturedScene(test)
	world, mesh := oneMeshScene()
	first, _ := newCountedRenderer(test)
	paused, pausedContext := newCountedRenderer(test)
	first.Draw(world, lens, 640, 480)
	paused.Draw(world, lens, 640, 480)
	before := pausedContext.bufferUploads[ElementArrayBuffer]
	mesh.Dirty = true
	for range 3 {
		first.Draw(world, lens, 640, 480)
	}
	paused.Draw(world, lens, 640, 480)
	if pausedContext.bufferUploads[ElementArrayBuffer] == before {
		test.Error("the paused renderer draws the mesh as it was before it changed")
	}
}

// A renderer made again after a lost context (Android's fresh frame) draws the mesh while the old
// one is unreachable but not yet collected, as a program that replaces its renderer does: once
// the old one is collected, the next draw of the mesh drops its buffers, so a phone that goes to
// the background many times does not pile them up on every mesh.
func TestAReplacedRenderersBuffersLeaveTheMeshOnceItIsCollected(test *testing.T) {
	_, _, lens := newTexturedScene(test)
	world, mesh := oneMeshScene()
	old, _ := newCountedRenderer(test)
	old.Draw(world, lens, 640, 480)
	replacement, _ := newCountedRenderer(test)
	replacement.Draw(world, lens, 640, 480)
	runtime.KeepAlive(old) // collected only after the replacement's first frame, as on a phone
	for range 10 {
		runtime.GC()
		replacement.Draw(world, lens, 640, 480)
	}
	if contexts := handles.Kept[meshStore, *meshBuffers](&mesh.GPU); len(*contexts) != 1 {
		test.Errorf("the mesh keeps buffers for %d contexts after the old renderer was collected, want 1", len(*contexts))
	}
}

// Drawing a mesh that two live renderers share allocates nothing per frame: looking for buffers
// of gone renderers on every draw is in place.
func TestAMeshSharedByTwoRenderersIsDrawnWithoutAllocating(test *testing.T) {
	_, _, lens := newTexturedScene(test)
	world, _ := oneMeshScene()
	first := sceneRendererOn(test, quietRecorder{newRecorder()})
	second := sceneRendererOn(test, quietRecorder{newRecorder()})
	first.Draw(world, lens, 640, 480)
	second.Draw(world, lens, 640, 480)
	allocations := testing.AllocsPerRun(1, func() {
		for range framesCounted {
			second.Draw(world, lens, 640, 480)
		}
	})
	if allocations != 0 {
		test.Errorf("%d frames of a shared mesh allocate %v times, want 0", framesCounted, allocations)
	}
	runtime.KeepAlive(first)
}

// vertexState is what a vertex array object holds: which attributes are on, the buffer each was
// described in, and the index buffer.
type vertexState struct {
	on       map[uint32]bool
	pointers map[uint32]Buffer
	elements Buffer
}

// vertexModel is a fake context that keeps the vertex state as a driver does, so a test can see
// what each draw reads, and counts the calls that set it.
type vertexModel struct {
	*recorder
	arrayBuffer Buffer
	current     VertexArray
	states      map[VertexArray]*vertexState
	reads       []string // what each draw read: each attribute that is on, its buffer, the indices
	calls       int      // calls that bind buffers or arrays, or switch or describe attributes
}

func newVertexModel() *vertexModel {
	return &vertexModel{recorder: newRecorder(), states: map[VertexArray]*vertexState{0: newVertexState()}}
}

func newVertexState() *vertexState {
	return &vertexState{on: map[uint32]bool{}, pointers: map[uint32]Buffer{}}
}

func (model *vertexModel) state() *vertexState { return model.states[model.current] }

func (model *vertexModel) BindBuffer(target Enum, buffer Buffer) {
	model.calls++
	if target == ElementArrayBuffer {
		model.state().elements = buffer
		return
	}
	model.arrayBuffer = buffer
}

func (model *vertexModel) EnableVertexAttribute(index uint32) {
	model.calls++
	model.state().on[index] = true
	model.recorder.EnableVertexAttribute(index)
}

func (model *vertexModel) DisableVertexAttribute(index uint32) {
	model.calls++
	model.state().on[index] = false
	model.recorder.DisableVertexAttribute(index)
}

func (model *vertexModel) DescribeVertexAttribute(index uint32, _ int, _ Enum, _ bool, _, _ int) {
	model.calls++
	model.state().pointers[index] = model.arrayBuffer
}

func (model *vertexModel) DrawArrays(mode Enum, first, count int) {
	model.read(false)
	model.recorder.DrawArrays(mode, first, count)
}

func (model *vertexModel) DrawElements(mode Enum, count int, kind Enum, offset int) {
	model.read(true)
	model.recorder.DrawElements(mode, count, kind, offset)
}

// read notes what a draw reads.
func (model *vertexModel) read(elements bool) {
	state := model.state()
	read := ""
	for _, index := range slices.Sorted(maps.Keys(state.on)) {
		if state.on[index] {
			read += fmt.Sprintf("%d:%d ", index, state.pointers[index])
		}
	}
	if elements {
		read += fmt.Sprintf("indices:%d", state.elements)
	}
	model.reads = append(model.reads, read)
}

// vertexArrayModel is a vertexModel of a context with vertex array objects.
type vertexArrayModel struct {
	*vertexModel
	made VertexArray
}

func (model *vertexArrayModel) CreateVertexArray() VertexArray {
	model.made++
	model.states[model.made] = newVertexState()
	return model.made
}

func (model *vertexArrayModel) DeleteVertexArray(VertexArray) {}

func (model *vertexArrayModel) BindVertexArray(array VertexArray) {
	model.calls++
	model.current = array
}

// drawVertexScenes draws frames that test what the vertex state must follow: the island twice, and
// a mesh drawn with a texture, without one, with new vertices, then with a texture again.
func drawVertexScenes(test *testing.T, functions Functions, model *vertexModel) (islandCalls int) {
	test.Helper()
	renderer := sceneRendererOn(test, functions)
	island := sample.Island()
	renderer.Draw(island, islandCamera(), 1280, 800)
	model.calls = 0
	renderer.Draw(island, islandCamera(), 1280, 800)
	islandCalls = model.calls
	textured := &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}}
	node := triangle(textured, []float32{0, 0, 1, 0, 0, 1})
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	world.Overlay.Drawing = &draw2d.List{}
	world.Overlay.Drawing.Rectangle(draw2d.Rectangle{X: 10, Y: 10, Width: 30, Height: 30}, 4, draw2d.MustHex("#ffffff"), draw2d.MustHex("#000000"), 1)
	_, _, lens := newTexturedScene(test)
	renderer.Draw(world, lens, 640, 480)
	node.Mesh.Material = &scene.Material{}
	renderer.Draw(world, lens, 640, 480)
	node.Mesh.Positions = append(node.Mesh.Positions, 0, 0, 2)
	node.Mesh.Normals = append(node.Mesh.Normals, 0, 1, 0)
	node.Mesh.Indices = append(node.Mesh.Indices, 1, 2, 3)
	node.Mesh.UVs = nil
	node.Mesh.Dirty = true
	renderer.Draw(world, lens, 640, 480)
	node.Mesh.Material = textured
	renderer.Draw(world, lens, 640, 480)
	return islandCalls
}

// With vertex array objects, every draw reads the same vertices, UVs and indices as without them,
// through switches from textured to not, a mesh's new vertices and the overlay drawn after the
// scene; and an unchanged frame of the island makes fewer calls to set them.
func TestVertexArrayObjectsDrawWhatDescribingEveryDrawDoes(test *testing.T) {
	without := newVertexModel()
	callsWithout := drawVertexScenes(test, without, without)
	with := &vertexArrayModel{vertexModel: newVertexModel()}
	callsWith := drawVertexScenes(test, with, with.vertexModel)
	if !slices.Equal(without.reads, with.reads) {
		for index := range min(len(without.reads), len(with.reads)) {
			if without.reads[index] != with.reads[index] {
				test.Fatalf("draw %d reads %q with vertex array objects, %q without", index, with.reads[index], without.reads[index])
			}
		}
		test.Fatalf("%d draws with vertex array objects, %d without", len(with.reads), len(without.reads))
	}
	if callsWith*2 > callsWithout {
		test.Errorf("an island frame makes %d vertex calls with vertex array objects, %d without: want at most half", callsWith, callsWithout)
	}
	test.Logf("vertex calls in an unchanged island frame: %d without, %d with", callsWithout, callsWith)
}

// fanMesh is a fan of triangles round the origin, every one with its own three vertices, so its
// vertex count is three times its triangles; with indices, or drawn in order without them.
func fanMesh(triangles int, indexed bool) (positions, normals []float32, indices []uint32) {
	for index := range triangles {
		x := float32(index)
		positions = append(positions, 0, 0, 0, x+1, 0, 0, x+1, 0, 1)
		normals = append(normals, 0, 1, 0, 0, 1, 0, 0, 1, 0)
		if indexed {
			first := uint32(3 * index)
			indices = append(indices, first, first+1, first+2)
		}
	}
	return positions, normals, indices
}

// reshape gives a mesh new vertices: a fan of that many triangles, and marks it changed.
func reshape(mesh *scene.Mesh, triangles int, indexed bool) {
	mesh.Positions, mesh.Normals, mesh.Indices = fanMesh(triangles, indexed)
	mesh.UVs = nil
	mesh.Dirty = true
}

// expectSameReads fails at the first draw that reads other vertices, UVs or indices with vertex
// array objects than without them.
func expectSameReads(test *testing.T, without, with []string) {
	test.Helper()
	for index := range min(len(without), len(with)) {
		if without[index] != with[index] {
			test.Fatalf("draw %d reads %q with vertex array objects, %q without", index, with[index], without[index])
		}
	}
	if len(without) != len(with) {
		test.Fatalf("%d draws with vertex array objects, %d without", len(with), len(without))
	}
}

// compareVertexReads runs the same frames over a context without vertex array objects and over
// one with them, and checks every draw reads the same.
func compareVertexReads(test *testing.T, frames func(test *testing.T, functions Functions, model *vertexModel)) {
	test.Helper()
	without := newVertexModel()
	frames(test, without, without)
	with := &vertexArrayModel{vertexModel: newVertexModel()}
	frames(test, with, with.vertexModel)
	if with.made == 0 {
		test.Fatal("no vertex array object was made: the frames did not take the new path")
	}
	expectSameReads(test, without.reads, with.reads)
}

// A mesh whose vertices are sent again at other sizes: grown, shrunk, without indices and with
// them again, textured and not, reads its own buffers and indices at every draw.
func TestAMeshSentAgainAtOtherSizesReadsWhatItHolds(test *testing.T) {
	compareVertexReads(test, func(test *testing.T, functions Functions, model *vertexModel) {
		renderer := sceneRendererOn(test, functions)
		textured := &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}}
		node := triangle(textured, []float32{0, 0, 1, 0, 0, 1})
		world := scene.New()
		world.Nodes = []*scene.Node{node}
		_, _, lens := newTexturedScene(test)
		renderer.Draw(world, lens, 640, 480)
		for step, shape := range []struct {
			triangles int
			indexed   bool
			material  *scene.Material
		}{{300, true, textured}, {1, true, &scene.Material{}}, {50, false, textured}, {2000, false, &scene.Material{}}, {7, true, textured}, {7, true, &scene.Material{}}} {
			reshape(node.Mesh, shape.triangles, shape.indexed)
			node.Mesh.Material = shape.material
			renderer.Draw(world, lens, 640, 480)
			if len(model.reads) == 0 {
				test.Fatalf("step %d drew nothing", step)
			}
		}
	})
}

// Two scene renderers and a flat one share a context, as a page with a map beside its scene does:
// each draws the same mesh in turn, the flat one in between, and every draw reads its own
// renderer's buffers.
func TestTwoSceneRenderersAndAFlatOneOnOneContextReadTheirOwnVertices(test *testing.T) {
	compareVertexReads(test, func(test *testing.T, functions Functions, model *vertexModel) {
		first := sceneRendererOn(test, functions)
		second := sceneRendererOn(test, functions)
		flat := flatRendererOn(test, functions)
		textured := &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}}
		node := triangle(textured, []float32{0, 0, 1, 0, 0, 1})
		plain := triangle(&scene.Material{}, nil)
		world := scene.New()
		world.Nodes = []*scene.Node{node, plain}
		world.Overlay.Drawing = &draw2d.List{}
		world.Overlay.Drawing.Rectangle(draw2d.Rectangle{X: 10, Y: 10, Width: 30, Height: 30}, 4, draw2d.MustHex("#ffffff"), draw2d.MustHex("#000000"), 1)
		var card draw2d.List
		card.Rectangle(draw2d.Rectangle{X: 5, Y: 5, Width: 50, Height: 20}, 6, draw2d.MustHex("#eeeeee"), draw2d.MustHex("#222222"), 1)
		card.Text("Harbour", 10, 18, 12, draw2d.Medium, draw2d.MustHex("#000000"))
		_, _, lens := newTexturedScene(test)
		for round := range 3 {
			first.Draw(world, lens, 640, 480)
			flat.Draw(&card, draw2d.MustHex("#ffffff"), 200, 100, 1)
			second.Draw(world, lens, 320, 240)
			if round == 1 {
				reshape(node.Mesh, 40, true) // the first renderer's next draw sends it again; the second's too
			}
			second.DrawViews(world, lens, 1, []View{{Width: 100, Height: 100, View: lens.ViewMatrix(), Projection: lens.ProjectionMatrix(1), Eye: lens.Position}})
			flat.Draw(&card, draw2d.MustHex("#ffffff"), 200, 100, 1)
		}
		if !slices.ContainsFunc(model.reads, func(read string) bool { return read != "" }) {
			test.Fatal("no draw read any vertices")
		}
	})
}

// A mesh cut into pieces, because the device reads only 16-bit indices, then sent again whole
// and cut again, reads each piece's own buffers: the pieces kept past the slice's length keep
// their vertex array objects.
func TestAMeshCutIntoPiecesAndSentAgainReadsEachPiecesBuffers(test *testing.T) {
	const manyTriangles = 30000 // 90,000 vertices: more than 16-bit indices number
	compareVertexReads(test, func(test *testing.T, functions Functions, model *vertexModel) {
		model.recorder.limits = Limits{LargestTextureSide: unlimited.LargestTextureSide}
		renderer := sceneRendererOn(test, functions)
		node := triangle(&scene.Material{}, nil)
		world := scene.New()
		world.Nodes = []*scene.Node{node}
		_, _, lens := newTexturedScene(test)
		for _, triangles := range []int{manyTriangles, 3, manyTriangles, 2 * manyTriangles, 3} {
			reshape(node.Mesh, triangles, true)
			renderer.Draw(world, lens, 640, 480)
		}
	})
}

// A program that builds a mesh again writes the new value over the old one (*terrain =
// *rebuilt), keeping the pointer its nodes hold. The value written carries no handles, so the
// store finds the mesh's buffers by its address and fills them again: new ones would stay beside
// the old until the mesh, still in use, is collected, a set more for every rebuild.
func TestAMeshWrittenOverInPlaceIsFilledIntoItsOwnBuffersAgain(test *testing.T) {
	store := newMeshStore(newRecorder(), Limits{}, &notices{})
	terrain := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 0, 1}, Indices: []uint32{0, 1, 2}}
	before := store.upload(terrain, &scene.Material{})
	*terrain = scene.Mesh{Positions: []float32{0, 0, 0, 2, 0, 0, 0, 0, 2}, Indices: []uint32{0, 1, 2}, Dirty: true}
	if after := store.upload(terrain, &scene.Material{}); after != before {
		test.Errorf("the rebuilt mesh got new buffers %p beside its old %p", after, before)
	}
	kept := 0
	for range store.made.All() {
		kept++
	}
	if kept != 1 {
		test.Errorf("the store keeps %d meshes' buffers, want the one mesh's", kept)
	}
}
