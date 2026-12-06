package frameloop

import (
	"time"

	"github.com/akrck02/go-renderer/window"
)

// FrameCap keeps a drawing thread to at most one frame per Interval (Android's
// Options.MaxFramesPerSecond). It is plain Go, without the window system, so its rule is tested on
// any computer.
type FrameCap struct {
	Interval  time.Duration // between the starts of two frames
	lastFrame time.Time     // when the last frame began, painted or not
}

// Begin tells whether a frame may begin at now, and if so counts it. A frame counts from its
// start, so its own work is inside the interval, and whether it is painted or not: a frame whose
// picture would repeat the last one (Application.Unchanged) still ran the program's update, and
// not counting it let a continuous program update as fast as the processor allows.
func (limit *FrameCap) Begin(now time.Time) bool {
	if now.Sub(limit.lastFrame) < limit.Interval {
		return false
	}
	limit.lastFrame = now
	return true
}

// Wait is how long, from now, until the next frame may begin: zero or less when it may now.
func (limit *FrameCap) Wait(now time.Time) time.Duration {
	return limit.lastFrame.Add(limit.Interval).Sub(now)
}

// FrameSchedule is when a drawing thread draws next: as soon as the cap lets it (Asked: input
// came, the program called Wake, or a frame was not the last one wanted), at a time the program
// asked for (Feed.RequestFrame with a delay), or not until something happens.
type FrameSchedule struct {
	Asked bool
	at    time.Time // when a frame asked for with a delay is due; zero for none
}

// RequestAt asks for a frame at a time: of two requests, the earlier stands.
func (schedule *FrameSchedule) RequestAt(at time.Time) {
	if schedule.at.IsZero() || at.Before(schedule.at) {
		schedule.at = at
	}
}

// Arrive turns a frame asked for at a time that has come into one asked for now.
func (schedule *FrameSchedule) Arrive(now time.Time) {
	if !schedule.at.IsZero() && !now.Before(schedule.at) {
		schedule.at, schedule.Asked = time.Time{}, true
	}
}

// Wait is how long, from now, the drawing thread may sleep before its next frame is due, and false
// when none is: it sleeps until something happens.
func (schedule *FrameSchedule) Wait(now time.Time, limit *FrameCap) (time.Duration, bool) {
	if schedule.Asked {
		return limit.Wait(now), true
	}
	if !schedule.at.IsZero() {
		return schedule.at.Sub(now), true
	}
	return 0, false
}

// PaintWanted tells whether a frame is painted. A new surface (fresh: back from the background) is
// empty, and a surface behind its window's new size (a rotation) takes that size only once a frame
// is shown: both are painted even if the frame looks the same as the one shown before. Otherwise a
// frame that ran no step shows nothing new, and one whose picture repeats the last
// (Application.Unchanged) is not painted either.
func PaintWanted(app *window.Application, fresh, behind, stepped bool) bool {
	return fresh || behind || stepped && (app.Unchanged == nil || !app.Unchanged(app))
}
