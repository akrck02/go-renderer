package android

import (
	"time"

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

// frameSchedule is when the drawing thread draws next: as soon as the cap lets it (asked: input
// came, the program called Wake, or a frame was not the last one wanted), at a time the program
// asked for (Feed.RequestFrame with a delay), or not until something happens.
type frameSchedule struct {
	asked bool
	at    time.Time // when a frame asked for with a delay is due; zero for none
}

// requestAt asks for a frame at a time: of two requests, the earlier stands.
func (schedule *frameSchedule) requestAt(at time.Time) {
	if schedule.at.IsZero() || at.Before(schedule.at) {
		schedule.at = at
	}
}

// arrive turns a frame asked for at a time that has come into one asked for now.
func (schedule *frameSchedule) arrive(now time.Time) {
	if !schedule.at.IsZero() && !now.Before(schedule.at) {
		schedule.at, schedule.asked = time.Time{}, true
	}
}

// wait is how long, from now, the drawing thread may sleep before its next frame is due, and false
// when none is: it sleeps until something happens.
func (schedule *frameSchedule) wait(now time.Time, limit *frameCap) (time.Duration, bool) {
	if schedule.asked {
		return limit.wait(now), true
	}
	if !schedule.at.IsZero() {
		return schedule.at.Sub(now), true
	}
	return 0, false
}

// paintWanted tells whether a frame is painted. A new surface (fresh: back from the background) is
// empty, and a surface behind its window's new size (a rotation) takes that size only once a frame
// is shown: both are painted even if the frame looks the same as the one shown before. Otherwise a
// frame that ran no step shows nothing new, and one whose picture repeats the last
// (Application.Unchanged) is not painted either.
func paintWanted(app *window.Application, fresh, behind, stepped bool) bool {
	return fresh || behind || stepped && (app.Unchanged == nil || !app.Unchanged(app))
}
