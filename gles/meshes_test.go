package gles

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint"
)

func TestMeshesAreUploadedOnce(test *testing.T) {
	fake := newRecorder()
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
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
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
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
	first, err := NewSceneRenderer(newRecorder(), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	first.Draw(world, islandCamera(), 1280, 800)
	// a phone came back from the background: a new graphics context, a new renderer
	fake := newRecorder()
	second, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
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
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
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
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world, lens := aForest()
	renderer.Draw(world, lens, 640, 480)
	if len(fake.indexBuffers) == 0 {
		test.Fatal("the forest sent no indices")
	}
	if largest := fake.largestIndex(test); largest >= math.MaxUint16 {
		test.Errorf("an index buffer holds index %d; every index must stay below %d", largest, math.MaxUint16)
	}
}
