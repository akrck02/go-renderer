package android

import (
	"time"

	"github.com/akrck02/go-renderer/frameloop"
	"github.com/akrck02/go-renderer/window"
)

// frameCap keeps the drawing thread to at most one frame per interval (Options.MaxFramesPerSecond).
// It is plain Go, without the activity, so its rule is tested on any computer.
type frameCap struct {
	interval  time.Duration // between the starts of two frames
	lastFrame time.Time     // when the last frame began, painted or not
}

// begin tells whether a frame may begin at now, and if so counts it. A frame counts from its
// start, so its own work is inside the interval, and whether it is painted or not: a frame whose
// picture would repeat the last one (Application.Unchanged) still ran the program's update, and
// not counting it let a continuous program update as fast as the processor allows.
func (limit *frameCap) begin(now time.Time) bool {
	if now.Sub(limit.lastFrame) < limit.interval {
		return false
	}
	limit.lastFrame = now
	return true
}

// wait is how long, from now, until the next frame may begin: zero or less when it may now.
func (limit *frameCap) wait(now time.Time) time.Duration {
	return limit.lastFrame.Add(limit.interval).Sub(now)
}

// stepper is the clock the drawing thread steps the program with: a frameloop.Clock, or a test's
// that keeps time without waiting for it.
type stepper interface {
	StepOnce(app *window.Application) error
	Advance(app *window.Application) error
	BorrowStep(app *window.Application) error
	Steps() int
}

var _ stepper = (*frameloop.Clock)(nil)

// stepFrame runs a frame's update steps and tells whether any ran. A program that draws on demand
// runs one step a frame, as on every platform. One that draws continuously runs as many as the
// time since the last frame requires, as the desktop and the browser do, so its pace follows the
// clock: at one step a frame, a game ran twice as fast at 120 frames a second and slowed down on a
// phone that could not keep 60. When the frame's size changed (resized) and no step was due, it
// borrows one from the next frame's time, as the desktop does, so a layout made in Update is made
// for the size the frame is drawn at.
func stepFrame(clock stepper, app *window.Application, resized bool) (bool, error) {
	if app.DrawOnDemand {
		return true, clock.StepOnce(app)
	}
	before := clock.Steps()
	if err := clock.Advance(app); err != nil {
		return false, err
	}
	if clock.Steps() == before && resized {
		if err := clock.BorrowStep(app); err != nil {
			return false, err
		}
	}
	return clock.Steps() > before, nil
}

// paintWanted tells whether a frame is painted. A new surface (fresh: back from the background) is
// empty, and a surface behind its window's new size (a rotation) takes that size only once a frame
// is shown: both are painted even if the frame looks the same as the one shown before. Otherwise a
// frame that ran no step shows nothing new, and one whose picture repeats the last
// (Application.Unchanged) is not painted either.
func paintWanted(app *window.Application, fresh, behind, stepped bool) bool {
	return fresh || behind || stepped && (app.Unchanged == nil || !app.Unchanged(app))
}
