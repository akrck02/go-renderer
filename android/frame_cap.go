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
	Steps() int
}

var _ stepper = (*frameloop.Clock)(nil)

// stepFrame runs a frame's update steps and tells whether any ran. A program that draws on demand
// runs one step a frame, as on every platform. One that draws continuously runs as many as the
// time since the last frame requires, as the desktop and the browser do, so its pace follows the
// clock: at one step a frame, a game ran twice as fast at 120 frames a second and slowed down on a
// phone that could not keep 60.
func stepFrame(clock stepper, app *window.Application) (bool, error) {
	if app.DrawOnDemand {
		return true, clock.StepOnce(app)
	}
	before := clock.Steps()
	err := clock.Advance(app)
	return clock.Steps() > before, err
}
