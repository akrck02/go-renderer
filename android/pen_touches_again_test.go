package android

import (
	"strings"
	"testing"
)

// Hunter q, round 133: a pen that lifts while a hand rests on the screen and then touches again.
// The pen's events are read in the activity's cgo code, so this test reads it (functionBody).

// The stream began with the pen, so it stays the pen's while the palm is down. When the pen
// touches again, Android tells it with ACTION_POINTER_DOWN, not ACTION_DOWN: the pen's reader must
// press its button then, or the press starts at the pen's first move, and a quick tap that does
// not move clicks nothing.
func TestAPenTouchingAgainBesideARestingHandPressesAtOnce(test *testing.T) {
	pen := functionBody(test, "func (reader *queueReader) penMotion(")
	if !strings.Contains(pen, "AMOTION_EVENT_ACTION_POINTER_DOWN") {
		test.Fatal("penMotion does not handle ACTION_POINTER_DOWN: a pen touching again beside a resting hand presses only when it moves")
	}
}
