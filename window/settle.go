package window

import (
	"time"

	"github.com/akrck02/go-renderer/input"
)

// settleLimit is how long a Headless application waits for its picture to stop moving: it goes
// on drawing while the program asks for a frame sooner than shortestWait (something eases into
// place). A frame asked for later is not motion (a caret's next blink, a note's end) and is not
// waited for.
const settleLimit = 2 * time.Second

// settlingFrames is how many frames a Headless application draws before it looks whether its
// picture still moves: enough for every buffer to be uploaded and the camera to settle.
const settlingFrames = 3

// SettleForCapture draws the frames a Headless application shows before its capture:
// settlingFrames of them, then more while the program still moves (settle). drawFrame runs one
// frame of the application, its input and update step included. The backend then draws the
// frame it saves.
func SettleForCapture(app *Application, drawFrame func() error) error {
	for range settlingFrames {
		if err := drawFrame(); err != nil {
			return err
		}
	}
	if app.Input == nil {
		return nil
	}
	return settle(app.Input.Feed(), drawFrame, time.Sleep)
}

// settle draws frames while the program asks the feed for the next one soon, so a capture shows
// the interface at rest rather than half way through a motion. It judges the delay asked
// (Feed.AskedFrameDelay), as the loops do, then takes the request: the time left
// (Feed.TakeFrameRequest) has been shortened by the frame that asked, and a draw of 2 ms brings a
// caret's 101 ms blink under shortestWait, to be drawn again until the limit.
//
// The limit is real time as well as the sum of the delays asked for: a program that asks for every
// frame at once, as one whose numbers never settle does, counted each frame as a millisecond and
// drew 2,000 of them, over a minute, before its capture.
func settle(feed input.Feed, drawFrame func() error, sleep func(time.Duration)) error {
	started, waited := time.Now(), time.Duration(0)
	for waited < settleLimit && time.Since(started) < settleLimit {
		delay, requested := feed.AskedFrameDelay()
		feed.TakeFrameRequest()
		if !requested || delay >= shortestWait {
			return nil
		}
		sleep(delay)
		waited += max(delay, time.Millisecond)
		if err := drawFrame(); err != nil {
			return err
		}
	}
	return nil
}
