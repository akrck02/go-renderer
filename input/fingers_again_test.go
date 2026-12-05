package input

import "testing"

// Hunter q, round 53: input under stress.

// Two fingers lifted and put down again between two steps are a new gesture, not a pinch and a
// pan from where the first two were: Android and the browsers give a new finger the lowest
// number free, so the new pair has the old pair's numbers, and a quick second pinch elsewhere
// jumps the camera across the scene.
func TestTwoFingersPutDownAgainBetweenStepsStartANewGesture(test *testing.T) {
	test.Skip("hunter: two fingers lifted and put down again within a step, with their numbers reused, read as a pinch and pan from the old pair (severity 2, pre-existing)")
	state := NewState()
	var pointer TouchPointer
	var follower TwoFingers
	pointer.Begin(state, 0, 0, 0, 1)
	pointer.Begin(state, 1, 100, 0, 1)
	follower.Step(state)
	state.Feed().EndFrame()
	pointer.End(state, 0, 0, 0, 1)
	pointer.End(state, 1, 100, 0, 1)
	pointer.Begin(state, 0, 500, 500, 1)
	pointer.Begin(state, 1, 510, 500, 1)
	if gesture, following := follower.Step(state); following {
		test.Errorf("two fingers just put down read as %+v", gesture)
	}
}
