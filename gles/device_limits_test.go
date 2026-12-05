package gles

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// The tests of the device-limits plan (plans/device-limits/final.md) that need no Limits yet.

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
func aForest() (*scene.Scene, camera.Lens) {
	const copies, perRow = 1000, 40
	instances := &scene.Instances{}
	for copy := range copies {
		offset := graphics.Vector{float32(copy%perRow) * 0.2, 0, float32(copy/perRow) * 0.2, 0}
		instances.Transforms = append(instances.Transforms, graphics.Translate(offset))
	}
	world := scene.New()
	world.Nodes = []*scene.Node{{Name: "forest", Mesh: gridMesh(10), Instances: instances}}
	lens := camera.Lens{Position: graphics.Vector{4, 20, 15, 1}, Target: graphics.Vector{4, 0, 2.5, 1},
		Up: graphics.Vector{0, 1, 0, 0}, FieldOfViewRadians: 1.2, Near: 0.1, Far: 200}
	return world, lens
}

// A device without large indices reads indices below 65,535 only, and a merged batch is the
// planner's own mesh: the plan caps it at 65,535 vertices so it never needs splitting. Today a
// thousand merged copies of a hundred-vertex mesh are one mesh of a hundred thousand.
func TestEveryIndexOfAMergedBatchFitsInSixteenBits(test *testing.T) {
	test.Skip("hunter: a merged batch of instances is one mesh past 65,535 vertices, with indices no ES 2 GPU without OES_element_index_uint reads (severity 2)")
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

// quietRecorder is a recorder that keeps nothing per call, so counting allocations counts the
// renderer's only.
type quietRecorder struct{ *recorder }

func (quietRecorder) DrawArrays(Enum, int, int)                        {}
func (quietRecorder) DrawElements(Enum, int, Enum, int)                {}
func (quietRecorder) SetViewport(int, int, int, int)                   {}
func (quietRecorder) SetClearColor(float32, float32, float32, float32) {}
func (quietRecorder) Clear(Enum)                                       {}

// unchangedFrameAllocations draws a world twice, then counts what a third unchanged frame allocates.
func unchangedFrameAllocations(test *testing.T, world *scene.Scene, lens camera.Lens) float64 {
	test.Helper()
	renderer, err := NewSceneRenderer(quietRecorder{newRecorder()}, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Draw(world, lens, 640, 480)
	renderer.Draw(world, lens, 640, 480)
	return testing.AllocsPerRun(10, func() { renderer.Draw(world, lens, 640, 480) })
}

// The plan promises no cost per frame: a second frame of a scene that did not change allocates
// nothing. Checked today, before the fitting is added, so the fitting cannot add any unseen.
func TestASecondUnchangedSceneFrameAllocatesNothing(test *testing.T) {
	world, lens := aForest()
	world.Nodes[0].Mesh.Material = &scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}}
	world.Nodes = append(world.Nodes, triangle(&scene.Material{}, nil))
	if allocations := unchangedFrameAllocations(test, world, lens); allocations != 0 {
		test.Errorf("an unchanged frame allocated %v times", allocations)
	}
}

// A mesh without a material (a glTF file may have none) is drawn with a default one, which the
// planner makes anew for every such mesh in every frame (sceneplan's materialOrDefault): an
// allocation per mesh per frame, against the plan's "per frame: nothing".
func TestAnUnchangedFrameWithAMeshWithoutMaterialAllocatesNothing(test *testing.T) {
	test.Skip("hunter: each mesh without a material allocates a default material every frame (severity 1)")
	world, lens := aForest()
	if allocations := unchangedFrameAllocations(test, world, lens); allocations != 0 {
		test.Errorf("an unchanged frame with a mesh without material allocated %v times", allocations)
	}
}

// The overlay's side of the same promise: a second unchanged frame of glass, a light and cards
// allocates nothing.
func TestASecondUnchangedOverlayFrameAllocatesNothing(test *testing.T) {
	renderer, err := NewFlatRenderer(quietRecorder{newRecorder()}, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	list, background := litPanelFrame(), draw2d.MustHex("#202020")
	renderer.Draw(list, background, 800, 600, 1)
	renderer.Draw(list, background, 800, 600, 1)
	if allocations := testing.AllocsPerRun(10, func() { renderer.Draw(list, background, 800, 600, 1) }); allocations != 0 {
		test.Errorf("an unchanged overlay frame allocated %v times", allocations)
	}
}
