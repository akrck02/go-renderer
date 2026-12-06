package viewer

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// A viewer runs an update step, and asks whether the frame changed, on every frame: neither may
// allocate, still or walking, or a window left open fills the garbage collector's work for nothing.
func TestAViewersStepAndItsUnchangedQuestionAllocateNothing(test *testing.T) {
	session, app := newOnDemandSession(test)
	frame := func() {
		if err := session.advance(app, 1.0/60); err != nil {
			test.Fatal(err)
		}
		app.Input.Feed().EndFrame()
		app.Unchanged(app)
	}
	frame() // the ground's index is built once, at the first look
	if allocations := testing.AllocsPerRun(10, frame); allocations != 0 {
		test.Errorf("a still view's frame allocated %v times, want 0", allocations)
	}
	app.Input.Feed().SetKey(input.KeyW, true)
	frame()
	if allocations := testing.AllocsPerRun(10, frame); allocations != 0 {
		test.Errorf("a frame moving forward allocated %v times, want 0", allocations)
	}
}
