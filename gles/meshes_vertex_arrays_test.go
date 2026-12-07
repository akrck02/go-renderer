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
		renderer, err := NewSceneRenderer(functions, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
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
		first, err := NewSceneRenderer(functions, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		second, err := NewSceneRenderer(functions, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		flat, err := NewFlatRenderer(functions, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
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
		renderer, err := NewSceneRenderer(functions, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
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
