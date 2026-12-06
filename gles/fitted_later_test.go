package gles

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Hunter q, round 41: step 4's fitting at the 16-bit edge, and when what was fitted changes later.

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
				if !slices.Equal(sortedTriangles(trianglesDrawn(test, fake, mesh)), sortedTriangles(mesh.Indices)) {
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
		if !slices.Equal(sortedTriangles(trianglesDrawn(test, fake, mesh)), sortedTriangles(mesh.Indices)) {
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
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.quads.painter.Warn = func(string) {}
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

// A picture shrunk to the device and then changed is uploaded again from its new pixels: shrunk
// again when it is still too large, at its own size when it now fits, with sampling on that size.
func TestAShrunkPictureThatChangesIsFittedAgain(test *testing.T) {
	fake, renderer, reported := newFittedScene(test, smallDevice)
	_, _, lens := newTexturedScene(test)
	picture := draw2d.NewBlankImage(256, 256)
	texture := &scene.Texture{Picture: picture, Wrap: scene.Repeat}
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{Texture: texture}, []float32{0, 0, 1, 0, 0, 1})}
	renderer.Draw(world, lens, 640, 480)
	for _, change := range []struct {
		width, height int
		uploaded      [2]int
		repeats       bool
	}{{48, 30, [2]int{48, 30}, false}, {512, 128, [2]int{64, 16}, true}, {32, 32, [2]int{32, 32}, true}} {
		pixels := image.NewNRGBA(image.Rect(0, 0, change.width, change.height))
		pixels.Set(0, 0, color.NRGBA{255, 0, 0, 255})
		picture.Pixels = pixels
		picture.Changed()
		renderer.Draw(world, lens, 640, 480)
		if fake.pictureSides != change.uploaded {
			test.Errorf("a %d × %d change uploaded at %v, want %v", change.width, change.height, fake.pictureSides, change.uploaded)
		}
		if repeats := fake.parameters[TextureWrapS] == int32(Repeat); repeats != change.repeats {
			test.Errorf("a %d × %d change repeats: %v, want %v", change.width, change.height, repeats, change.repeats)
		}
	}
	if len(*reported) != 1 {
		test.Errorf("the program was told %q, want the shrink once", *reported)
	}
}

// trianglesDrawn reads the triangles a mesh was drawn with, in its own vertex numbers, whether it
// was drawn whole or in pieces.
func trianglesDrawn(test *testing.T, fake *pieceRecorder, mesh *scene.Mesh) []uint32 {
	test.Helper()
	pieces := onlyBuffersOf(test, mesh).pieces
	if len(pieces) == 1 && pieces[0].vertices == nil {
		var triangles []uint32
		for at := 0; at+2 <= len(fake.indexBuffers[0]); at += 2 {
			triangles = append(triangles, uint32(binary.LittleEndian.Uint16(fake.indexBuffers[0][at:])))
		}
		return triangles
	}
	return drawnTriangles(test, fake, mesh)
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
