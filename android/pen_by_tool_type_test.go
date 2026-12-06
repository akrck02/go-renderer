package android

import (
	"os"
	"strings"
	"testing"
)

// Hunter q, round 125: which events go the pen's way (c55, 49c6124). Unproven on a device: the
// routing is in the activity's cgo code, so this test reads it.

// Android marks every event of a touch screen that can take a stylus with SOURCE_STYLUS, fingers
// included, and asks programs to tell a stylus by each pointer's tool type
// (MotionEvent.getToolType): "this bit merely indicates that an input device is capable of
// obtaining input from a stylus". On a tablet with a pen, routing by the source alone sends every
// finger the pen's way: no touches, so no pinch and no two-finger pan.
func TestAFingerOnAScreenThatTakesAPenIsStillAFinger(test *testing.T) {
	test.Skip("hunter: motion routes by SOURCE_STYLUS, which a pen-capable touch screen sets on finger events too, so fingers there become a pen and pinch no more; unproven on a device (severity 2, regression 49c6124)")
	source, err := os.ReadFile("input.go")
	if err != nil {
		test.Fatal(err)
	}
	routing := string(source)
	start := strings.Index(routing, "func (reader *queueReader) motion(")
	if start < 0 {
		test.Fatal("input.go has no queueReader.motion to read")
	}
	end := strings.Index(routing[start:], "\n}\n")
	motion := routing[start : start+end]
	if strings.Contains(motion, "AINPUT_SOURCE_STYLUS") && !strings.Contains(motion, "AMotionEvent_getToolType") {
		test.Fatal("queueReader.motion sends an event the pen's way by its source alone, without the pointer's tool type")
	}
}
