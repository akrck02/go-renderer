package android

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/frameloop"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
)

// Hunter q, round 83: a window dragged for longer than two frames.

// staleFrames plays the drawing thread at a cap with a window whose size changes on each of
// several frames in a row, its surface one frame behind, as TestAFramePaintedAfterAResizeIsLaidOutForItsSize
// does, and gives the painted frames whose layout was made for another size.
func staleFrames(framesPerSecond int, sizes []size) []int {
	app := &window.Application{Input: input.NewState()}
	var laidOut size
	app.Update = func(app *window.Application, _ float64) error {
		laidOut = size{app.Input.FramebufferWidth, app.Input.FramebufferHeight}
		return nil
	}
	clock := &fakeClock{now: time.Unix(0, 0), previous: time.Unix(0, 0)}
	surface, window := sizes[0], sizes[0]
	var stale []int
	for frame := range 30 {
		clock.now = clock.now.Add(time.Second / time.Duration(framesPerSecond))
		if change := frame - 4; change >= 0 && change < len(sizes) {
			window = sizes[change]
		}
		before := size{app.Input.FramebufferWidth, app.Input.FramebufferHeight}
		app.Input.FramebufferWidth, app.Input.FramebufferHeight = surface.width, surface.height
		stepped, err := frameloop.StepFrame(clock, app, surface != before)
		if err != nil {
			return []int{-1}
		}
		if !paintWanted(app, frame == 0, surface != window, stepped) {
			continue
		}
		if laidOut != surface {
			stale = append(stale, frame)
		}
		surface = window
	}
	return stale
}

// A window dragged in split screen changes size on many frames in a row. Every frame painted
// while it moves is laid out for its own size, at a cap of 60 and of 120: the borrowed step is
// what makes a frame with no step due lay itself out again.
func TestEveryFramePaintedWhileAWindowIsDraggedIsLaidOutForItsSize(test *testing.T) {
	test.Skip("hunter: at a cap of 120, a window that changes size on frame after frame (a split-screen drag) paints frames 8 and 10 laid out for the previous size: frameloop.StepFrame borrows only one owed step at a time, and half a step a frame repays it only every other frame; 97ddc42 and b50 cover two changes in a row, not a drag (severity 2, pre-existing)")
	dragged := []size{{1080, 2400}, {1100, 2300}, {1120, 2200}, {1140, 2100}, {1160, 2000}, {1180, 1900}, {1200, 1800}}
	for _, framesPerSecond := range []int{60, 120} {
		if stale := staleFrames(framesPerSecond, dragged); len(stale) > 0 {
			test.Errorf("at a cap of %d: frames %v were painted with a layout for another size", framesPerSecond, stale)
		}
	}
}

// The pace test runs on a fake clock that copies frameloop.Clock; this one runs
// frameloop.StepFrame on the real clock, so a change to either that broke the pace on a phone
// still fails here. A resized first frame borrows a step; a frame 100 milliseconds later runs the
// 6 steps of 1/60 of a second that time holds, less the borrowed one (a loaded machine only makes
// it later, and never more than the clock's quarter of a second).
func TestTheRealClockRunsAsManyStepsAsALateFrameHolds(test *testing.T) {
	updates := 0
	app := &window.Application{Input: input.NewState()}
	app.Update = func(*window.Application, float64) error { updates++; return nil }
	clock := frameloop.NewClock(1.0 / 60)
	if _, err := frameloop.StepFrame(clock, app, true); err != nil {
		test.Fatal(err)
	}
	if updates < 1 {
		test.Fatalf("a resized first frame ran %d steps, want a borrowed one", updates)
	}
	const late = 100 * time.Millisecond
	time.Sleep(late)
	before := updates
	if _, err := frameloop.StepFrame(clock, app, false); err != nil {
		test.Fatal(err)
	}
	if steps := updates - before; steps < 5 || steps > 16 {
		test.Errorf("a frame %v late ran %d steps, want about 6 (at most 15, the quarter-second cap)", late, steps)
	}
}
