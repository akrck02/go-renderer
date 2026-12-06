package input

import "testing"

// Hunter q, round 118: since a54, claiming the mouse leaves the fingers out of the cameras' copy
// (Unclaimed), whose touches reuse one slice the state keeps.

// pinchStep puts two fingers down at a spread, optionally claims the mouse, and follows the
// gesture on the cameras' copy, as the viewer does every step.
func pinchStep(state *State, follower *TwoFingers, spread float64, claimed bool) (Gesture, bool) {
	state.Feed().SetTouch(1, 100, 100)
	state.Feed().SetTouch(2, 100+spread, 100)
	if claimed {
		state.ClaimMouse()
	}
	copied := state.Unclaimed()
	gesture, following := follower.Step(&copied)
	state.Feed().EndFrame()
	return gesture, following
}

// A pinch that passes over a panel for a step, which claims the mouse, starts again when the
// panel lets go: the camera does not jump by all the spread it did not see.
func TestAPinchClaimedForAStepStartsAgainAfterIt(test *testing.T) {
	state, follower := NewState(), &TwoFingers{}
	pinchStep(state, follower, 100, false)
	if _, following := pinchStep(state, follower, 120, true); following {
		test.Error("the camera followed a pinch the panel claimed")
	}
	if gesture, following := pinchStep(state, follower, 400, false); following {
		test.Errorf("the step after the claim spread the camera by %v: the pinch did not start again", gesture.Spread)
	}
	if gesture, following := pinchStep(state, follower, 440, false); !following || gesture.Spread != 1.1 {
		test.Errorf("the step after that gave %+v, %v: want a spread of 1.1", gesture, following)
	}
}

// The copy's fingers are its own: lifting one from the copy leaves the state's, and the next
// copy, with every finger.
func TestLiftingAFingerFromTheCopyLeavesTheState(test *testing.T) {
	state := NewState()
	state.Feed().SetTouch(1, 10, 10)
	state.Feed().SetTouch(2, 50, 10)
	copied := state.Unclaimed()
	copied.Feed().LiftTouch(1)
	if len(state.Touches()) != 2 || state.Touches()[0].Finger != 1 {
		test.Errorf("lifting a finger from the copy changed the state's fingers to %v", state.Touches())
	}
	if next := state.Unclaimed(); len(next.Touches()) != 2 {
		test.Errorf("the next copy has %d fingers, want 2", len(next.Touches()))
	}
}
