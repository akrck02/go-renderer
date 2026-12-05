package android

import "time"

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
