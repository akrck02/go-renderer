package gles

import (
	"runtime"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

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
	collectortest.WaitFor(func() bool { return counter.liveObjects()-before <= spare },
		func() { renderer.Draw(world, lens, 640, 480) }) // a frame after the collection lets the GPU's objects go
	if grown := counter.liveObjects() - before; grown > spare {
		test.Errorf("after %d meshes were replaced the context holds %d more objects than with the first, want at most %d", replacements, grown, spare)
	}
}
