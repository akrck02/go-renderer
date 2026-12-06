package gles

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// The device-limits plan's step 4 (plans/device-limits/final.md): what a renderer uploads is
// fitted to the Limits its device answered when the renderer was made.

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
func newFittedScene(test *testing.T, limits Limits) (*pieceRecorder, *SceneRenderer, *[]string) {
	test.Helper()
	fake := &pieceRecorder{recorder: newRecorder()}
	fake.limits = limits
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	reported := &[]string{}
	renderer.quads.painter.Warn = func(message string) { *reported = append(*reported, message) }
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

// drawnTriangles reads the triangles a split mesh was drawn with, back in the mesh's own vertex
// numbers, piece after piece.
func drawnTriangles(test *testing.T, fake *pieceRecorder, mesh *scene.Mesh) []uint32 {
	test.Helper()
	buffers := onlyBuffersOf(test, mesh)
	if len(fake.indexBuffers) != len(buffers.pieces) {
		test.Fatalf("%d index buffers sent for %d pieces", len(fake.indexBuffers), len(buffers.pieces))
	}
	var triangles []uint32
	for index, piece := range buffers.pieces {
		for at := 0; at+2 <= len(fake.indexBuffers[index]); at += 2 {
			triangles = append(triangles, piece.vertices[binary.LittleEndian.Uint16(fake.indexBuffers[index][at:])])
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
	if !slices.Equal(*reported, []string{MeshSplit.Error()}) {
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

// A picture wider than the device's largest texture is uploaded shrunk to it, keeping its shape,
// and its sampling is decided on the uploaded size: a 256-texel square repeats with mipmaps, but
// shrunk to 64 on a device of 64 it is still a power of two; a 300 × 150 picture is not, but
// shrunk to 64 × 32 it is, and repeats.
func TestAPictureLargerThanTheDeviceIsShrunkAndSampledAtItsNewSize(test *testing.T) {
	cases := []struct {
		name         string
		width        int
		height       int
		uploaded     [2]int
		repeats      bool
		reportsTimes int
	}{
		{"a square of 256", 256, 256, [2]int{64, 64}, true, 1},
		{"300 by 150", 300, 150, [2]int{64, 32}, true, 1},
		{"100 by 60", 100, 60, [2]int{64, 38}, false, 1},
		{"one that fits", 48, 48, [2]int{48, 48}, false, 0},
	}
	for _, each := range cases {
		test.Run(each.name, func(test *testing.T) {
			fake, renderer, reported := newFittedScene(test, smallDevice)
			_, _, lens := newTexturedScene(test)
			texture := &scene.Texture{Picture: draw2d.NewBlankImage(each.width, each.height), Wrap: scene.Repeat}
			world := scene.New()
			world.Nodes = []*scene.Node{triangle(&scene.Material{Texture: texture}, []float32{0, 0, 1, 0, 0, 1})}
			renderer.Draw(world, lens, 640, 480)
			if fake.pictureSides != each.uploaded {
				test.Errorf("uploaded at %v, want %v", fake.pictureSides, each.uploaded)
			}
			if repeats := fake.parameters[TextureWrapS] == int32(Repeat); repeats != each.repeats {
				test.Errorf("repeats: %v, want %v", repeats, each.repeats)
			}
			if len(*reported) != each.reportsTimes {
				test.Errorf("the program was told %q, want the shrink %d times", *reported, each.reportsTimes)
			}
		})
	}
}

// Fitting costs only at upload: a second unchanged frame of a split mesh and a shrunk picture
// allocates nothing.
func TestAnUnchangedFrameOfFittedMeshesAndPicturesAllocatesNothing(test *testing.T) {
	fake := quietRecorder{newRecorder()}
	fake.limits = smallDevice
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.quads.painter.Warn = func(string) {}
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	picture := &scene.Texture{Picture: draw2d.NewBlankImage(256, 256)}
	world.Nodes = []*scene.Node{largeGrid(&scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}}),
		triangle(&scene.Material{Texture: picture}, []float32{0, 0, 1, 0, 0, 1})}
	renderer.Draw(world, lens, 640, 480)
	renderer.Draw(world, lens, 640, 480)
	if allocations := testing.AllocsPerRun(10, func() { renderer.Draw(world, lens, 640, 480) }); allocations != 0 {
		test.Errorf("an unchanged frame allocated %v times", allocations)
	}
}

// A picture drawn two ways (smooth on one mesh, sharp on another) is two textures, but shrinking
// it is the same work: it is shrunk once and uploaded once a sampling, and again only when it
// changes.
func TestAPictureDrawnTwoWaysIsShrunkOnce(test *testing.T) {
	fake, renderer, _ := newFittedScene(test, smallDevice)
	_, _, lens := newTexturedScene(test)
	picture := draw2d.NewBlankImage(256, 256)
	uvs := []float32{0, 0, 1, 0, 0, 1}
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{Texture: &scene.Texture{Picture: picture}}, uvs),
		triangle(&scene.Material{Texture: &scene.Texture{Picture: picture, Sharp: true}}, uvs)}
	renderer.Draw(world, lens, 640, 480)
	if renderer.textures.shrinks != 1 || fake.textureUploads != 2 {
		test.Fatalf("shrunk %d times and uploaded %d, want once and twice", renderer.textures.shrinks, fake.textureUploads)
	}
	picture.Changed()
	renderer.Draw(world, lens, 640, 480)
	if renderer.textures.shrinks != 2 {
		test.Errorf("after a change the picture was shrunk %d times in all, want 2", renderer.textures.shrinks)
	}
}
