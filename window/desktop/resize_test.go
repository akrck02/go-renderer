package desktop

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
)

// Hunter q, round 45: the resize follower's own failure, through a real window's size callback.

// A frame drawn from the size callback that fails is kept for the loop to return, and no frame is
// drawn from the callback after it: the next resize must not draw over the failure or replace it.
func TestAFrameThatFailsWhileResizingIsKeptAndStopsTheCallbacksDrawing(test *testing.T) {
	glfwWindow := openScreenTestWindow(test, 400, 300)
	updates, draws := 0, 0
	failed := errors.New("the frame could not be drawn")
	follower := followResizing(glfwWindow, countingApplication(&updates), window.NewClock(1), func() error {
		draws++
		return failed
	})
	for _, width := range []int{500, 600, 700} {
		glfwWindow.SetSize(width, 300)
		deadline := time.Now().Add(300 * time.Millisecond)
		for follower.width != width && time.Now().Before(deadline) {
			glfw.WaitEventsTimeout(0.05)
		}
	}
	if draws != 1 || !errors.Is(follower.failure, failed) {
		test.Errorf("three resizes drew %d frames from the callback and kept %v; want one, and its failure", draws, follower.failure)
	}
}

// Hunter q, round 82: lesson 5 of the tutorial animates under viewer.Edit, which draws on demand,
// and asks for the next frame at every step (state.RequestFrame(0)).

// slowFrame is how long a frame takes on a slow computer: 20 frames a second.
const slowFrame = 50 * time.Millisecond

// A program drawing on demand that asks for every next frame is animating, so its steps should
// add up to the time that passed: lesson 5's lamp turns 1.5 radians a second by its steps, and
// its notices fade after six seconds of them. On demand, the loop runs one step of 1/60 s per
// frame whatever the frame took, so at 20 frames a second the lamp turns at a third of its speed,
// and a notice stayed over 15 s in the lesson's program under Xvfb; on a 144 Hz screen it all
// runs 2.4 times too fast.
func TestAnAnimatingProgramOnDemandGetsTheTimeThatPassed(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	app.DrawOnDemand, app.Input = true, input.NewState()
	size := [2]int{800, 600}
	follower := followerOf(app, &size)
	follower.clock = window.NewClock(1.0 / 60)
	const frames = 10
	started := time.Now()
	for range frames {
		app.Input.RequestFrame(0) // the lesson's lamp asks for the next frame at every step
		time.Sleep(slowFrame)
		if _, _, err := follower.frame(window.Surface{}, func() error { return nil }); err != nil {
			test.Fatal(err)
		}
	}
	passed := time.Since(started).Seconds()
	stepped := float64(updates) * follower.clock.Step()
	if math.Abs(stepped-passed) > 0.25*passed {
		test.Errorf("%d frames over %.2f s ran %d steps, %.2f s of the program's time", frames, passed, updates, stepped)
	}
}

// A window minimised has a framebuffer of 0 by 0, and the follower keeps that as the size the last
// step saw, so the window restored is a new size: its first frame runs a step, and the viewer
// lays itself out again for it.
func TestAWindowRestoredFromMinimisedRunsAStepForItsSize(test *testing.T) {
	updates := 0
	size := [2]int{800, 500}
	follower := followerOf(countingApplication(&updates), &size)
	follower.width, follower.height = size[0], size[1]
	size = [2]int{0, 0}
	if _, _, err := follower.frame(window.Surface{}, func() error { return nil }); err != nil {
		test.Fatal(err)
	}
	if follower.width != 0 || follower.height != 0 {
		test.Fatalf("the minimised window's size is kept as %d by %d; want 0 by 0", follower.width, follower.height)
	}
	follower.clock = window.NewClock(1) // left minimised long enough that the borrowed step is paid back
	size = [2]int{800, 500}
	if stepped, _, _ := follower.frame(window.Surface{}, func() error { return nil }); !stepped {
		test.Error("the restored window's first frame ran no step for its size")
	}
}
