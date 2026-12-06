package gles

import (
	"runtime"
	"testing"

	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 94: what a mesh leaves on the GPU once the program has let go of it.

// objectCounter is a context with vertex array objects that counts the buffers and vertex array
// objects made and deleted. Functions has no DeleteBuffer and VertexArrays no
// DeleteVertexArray yet; these are the methods a context would gain, named as GLES names them.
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

// A program that replaces a mesh again and again, as one that builds its terrain anew or loads
// one model after another does, keeps on the GPU only what the meshes it still draws need: the
// buffers and vertex array object of a mesh it let go of are deleted once the mesh is collected.
// Nothing deletes them: each replaced mesh leaves its vertex, index and UV buffers and, since
// 7422570, its vertex array object, for as long as the context lives. In a page, WebGL's object
// table keeps each one from JavaScript's collector too.
func TestAMeshLetGoOfLeavesNothingOnTheGPU(test *testing.T) {
	test.Skip("hunter: a replaced mesh's buffers and vertex array object are never deleted: 50 replaced meshes leave 150 GPU objects (severity 2, pre-existing for the buffers, regression 7422570 for the vertex array objects)")
	const replacements, spare = 50, 8
	counter := &objectCounter{vertexArrayModel: &vertexArrayModel{vertexModel: newVertexModel()}}
	renderer, err := NewSceneRenderer(counter, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world := scene.New()
	_, _, lens := newTexturedScene(test)
	world.Nodes = []*scene.Node{triangle(&scene.Material{}, nil)}
	renderer.Draw(world, lens, 640, 480)
	before := counter.liveObjects()
	for range replacements {
		world.Nodes = []*scene.Node{triangle(&scene.Material{}, nil)}
		renderer.Draw(world, lens, 640, 480)
	}
	runtime.GC()
	runtime.GC()
	renderer.Draw(world, lens, 640, 480) // a frame after the collection, where the GPU's objects can be let go
	if grown := counter.liveObjects() - before; grown > spare {
		test.Errorf("after %d meshes were replaced the context holds %d more objects than with the first, want at most %d", replacements, grown, spare)
	}
}
