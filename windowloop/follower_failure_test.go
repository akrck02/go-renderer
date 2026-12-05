package windowloop

import (
	"errors"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/frameloop"
	"github.com/go-gl/glfw/v3.4/glfw"
)

// Hunter q, round 45: the resize follower's own failure, through a real window's size callback.

// A frame drawn from the size callback that fails is kept for the loop to return, and no frame is
// drawn from the callback after it: the next resize must not draw over the failure or replace it.
func TestAFrameThatFailsWhileResizingIsKeptAndStopsTheCallbacksDrawing(test *testing.T) {
	glfwWindow := openScreenTestWindow(test, 400, 300)
	updates, draws := 0, 0
	failed := errors.New("the frame could not be drawn")
	follower := followResizing(glfwWindow, countingApplication(&updates), frameloop.NewClock(1), false, func() error {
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
