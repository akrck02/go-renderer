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
	dragged := []size{{1080, 2400}, {1100, 2300}, {1120, 2200}, {1140, 2100}, {1160, 2000}, {1180, 1900}, {1200, 1800}}
	for _, framesPerSecond := range []int{60, 120} {
		if stale := staleFrames(framesPerSecond, dragged); len(stale) > 0 {
			test.Errorf("at a cap of %d: frames %v were painted with a layout for another size", framesPerSecond, stale)
		}
	}
}
