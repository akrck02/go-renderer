package gles

import (
	"runtime"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 94: what a mesh leaves on the GPU once the program has let go of it.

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
// collections a test waits through for the collector's cleanups to run.
const plannerLetsGoAfterFrames, collectionAttempts = 2*60 + 2, 50

// A program that replaces a mesh again and again, as one that builds its terrain anew or loads
// one model after another does, keeps on the GPU only what the meshes it still draws need: the
// buffers and vertex array object of a mesh it let go of are deleted once the mesh is collected.
// Before, nothing deleted them: each replaced mesh left its vertex, index and UV buffers and,
// since 7422570, its vertex array object, for as long as the context lived. In a page, WebGL's
// object table kept each one from JavaScript's collector too.
func TestAMeshLetGoOfLeavesNothingOnTheGPU(test *testing.T) {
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
	// the planner lets go of a mesh it no longer meets one to two seconds later (sceneplan's
	// framesBetweenSweeps), and the collector frees it on a goroutine of its own, some time after
	for range plannerLetsGoAfterFrames {
		renderer.Draw(world, lens, 640, 480)
	}
	grown := counter.liveObjects() - before
	for attempt := 0; attempt < collectionAttempts && grown > spare; attempt++ {
		runtime.GC()
		time.Sleep(time.Millisecond)
		renderer.Draw(world, lens, 640, 480) // a frame after the collection, where the GPU's objects can be let go
		grown = counter.liveObjects() - before
	}
	if grown > spare {
		test.Errorf("after %d meshes were replaced the context holds %d more objects than with the first, want at most %d", replacements, grown, spare)
	}
}
