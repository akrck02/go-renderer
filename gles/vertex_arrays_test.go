package gles

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
)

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
	renderer, err := NewSceneRenderer(functions, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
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
