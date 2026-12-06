package android

import (
	"os"
	"strings"
	"testing"
)

// The input queue's events are read in the activity's cgo code, which runs only on a device, so
// this test reads its source. A pointer's index, id and position come from one helper each
// (actionPointer, pointerFinger, pointerPosition): the finger, mouse, touchpad and pen paths once
// decoded them apart, and a fix to one of the copies missed the others.
func TestEveryPathReadsAnEventsPointersThroughTheSameHelpers(test *testing.T) {
	source, err := os.ReadFile("input.go")
	if err != nil {
		test.Fatal(err)
	}
	for _, call := range []string{"AMOTION_EVENT_ACTION_POINTER_INDEX_MASK", "AMotionEvent_getPointerId(", "AMotionEvent_getX("} {
		if count := strings.Count(string(source), call); count != 1 {
			test.Errorf("input.go uses %s %d times; read it through its helper instead", call, count)
		}
	}
}
