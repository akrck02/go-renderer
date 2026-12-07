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
