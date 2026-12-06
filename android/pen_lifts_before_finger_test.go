package android

import (
	"os"
	"strings"
	"testing"
)

// Hunter q, round 129: a pen and a finger on the screen at once (c56, fec3cec). Unproven on a
// device: the pen's events are read in the activity's cgo code, so this test reads it.

// functionBody is the source of a function of input.go, from its signature to its closing brace.
func functionBody(test *testing.T, signature string) string {
	test.Helper()
	source, err := os.ReadFile("input.go")
	if err != nil {
		test.Fatal(err)
	}
	text := string(source)
	start := strings.Index(text, signature)
	if start < 0 {
		test.Fatalf("input.go has no %q to read", signature)
	}
	return text[start : start+strings.Index(text[start:], "\n}\n")]
}

// A pen that touches first is pointer 0, so its events go the pen's way; a finger (a hand resting
// on the screen) that touches after it is pointer 1 of the same events. When the pen lifts
// first, Android tells it with ACTION_POINTER_UP, not ACTION_UP: the pen's reader must let its
// button go then, or the left button stays held, a drag with nothing touching, until the pen
// comes back.
func TestAPenLiftedWhileAFingerStaysLetsItsButtonGo(test *testing.T) {
	test.Skip("hunter: penMotion ignores ACTION_POINTER_UP, so a pen lifted while a finger stays keeps the left button held; unproven on a device (severity 2, regression 49c6124)")
	pen := functionBody(test, "func (reader *queueReader) penMotion(")
	if !strings.Contains(pen, "AMOTION_EVENT_ACTION_POINTER_UP") {
		test.Fatal("penMotion does not handle ACTION_POINTER_UP: a pen lifted while a finger stays keeps its button held")
	}
}
