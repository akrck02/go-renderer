package windowloop

import (
	"strconv"
	"time"
)

// titleInterval is how often the frames per second are written in the title.
const titleInterval = time.Second

// updateTitle writes the frames per second in the title once a second, when the application asks
// for it and draws every frame.
func (running *loop) updateTitle() {
	if running.onDemand || !running.app.ShowFramesPerSecond {
		return
	}
	if frames, due := running.titleCounter.count(time.Now()); due {
		running.window.SetTitle(framesTitle(running.app.Title, running.app.Version, frames))
	}
}

// framesCounter counts frames and says, once an interval has passed, how many there were.
type framesCounter struct {
	frames int
	since  time.Time
}

// count adds a frame at now; it returns the frames of the interval when one has passed.
func (counter *framesCounter) count(now time.Time) (frames int, due bool) {
	counter.frames++
	if now.Sub(counter.since) < titleInterval {
		return 0, false
	}
	frames = counter.frames
	counter.frames, counter.since = 0, now
	return frames, true
}

// framesTitle is a window's title with its frames per second.
func framesTitle(title, version string, frames int) string {
	if version != "" {
		title += " " + version
	}
	return title + "   |   " + strconv.Itoa(frames) + " FPS"
}
