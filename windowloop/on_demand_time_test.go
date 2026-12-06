package windowloop

import (
	"math"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/frameloop"
	"github.com/akrck02/go-renderer/input"
)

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
	test.Skip("hunter: drawing on demand, an animating program gets one 1/60 s step per frame whatever the frame took, so lesson 5's lamp and notices run at the frame rate's pace (severity 2, pre-existing)")
	updates := 0
	app := countingApplication(&updates)
	app.DrawOnDemand, app.Input = true, input.NewState()
	size := [2]int{800, 600}
	follower := followerOf(app, &size)
	follower.clock = frameloop.NewClock(1.0 / 60)
	const frames = 10
	started := time.Now()
	for range frames {
		app.Input.RequestFrame(0) // the lesson's lamp asks for the next frame at every step
		time.Sleep(slowFrame)
		if _, err := follower.advance(); err != nil {
			test.Fatal(err)
		}
	}
	passed := time.Since(started).Seconds()
	stepped := float64(updates) * follower.clock.Step()
	if math.Abs(stepped-passed) > 0.25*passed {
		test.Errorf("%d frames over %.2f s ran %d steps, %.2f s of the program's time", frames, passed, updates, stepped)
	}
}
