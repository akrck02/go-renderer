package frameloop

import (
	"testing"
	"time"
)

// Hunter q, round 87: drags that pause, and drag after drag.

// aheadAfterFrames plays frames at 120 a second, each resized or not as resized says, and gives
// how far the program's steps ran ahead of the time that passed, in seconds.
func aheadAfterFrames(test *testing.T, frames int, resized func(frame int) bool) float64 {
	test.Helper()
	updates := 0
	app := countingApplication(&updates)
	const step = 1.0 / 60
	clock := NewClock(step)
	const frame = time.Second / 120
	clock.previous = time.Now()
	for index := range frames {
		clock.previous = clock.previous.Add(-frame)
		if _, err := StepFrame(clock, app, resized(index)); err != nil {
			test.Fatal(err)
		}
	}
	return float64(updates)*step - float64(frames)*frame.Seconds()
}

// A program never runs more than mostSecondsCaughtUp (and a step) ahead of its clock, however a
// window is dragged: a drag that pauses for a frame now and then, as a hand does and as size
// events that do not come every frame do, and one drag after another. Forgiving the debt at every
// unchanged frame lets the next frames borrow afresh, so a drag that pauses every fourth frame runs
// the program at one and a half times its pace for as long as it lasts, and each drag adds its
// quarter.
func TestAProgramStaysWithinAQuarterOfASecondOfItsClockThroughPausingDrags(test *testing.T) {
	test.Skip("hunter: ForgiveDebtLongerThanAStep on any unchanged frame resets the borrowing cap: a 4-second drag that pauses every fourth frame runs the program 2 s ahead of its clock (half again its pace), and four half-second drags 1.07 s, growing with each drag without bound, so a game's time and animations race while a window is dragged (severity 2, regression 099b774)")
	const testRunningSeconds = 0.02
	most := mostSecondsCaughtUp + 1.0/60 + testRunningSeconds
	examples := map[string]func(frame int) bool{
		"a drag that pauses every fourth frame":            func(frame int) bool { return frame%4 != 3 },
		"four drags of half a second, half a second apart": func(frame int) bool { return frame%120 < 60 },
	}
	for name, resized := range examples {
		if ahead := aheadAfterFrames(test, 480, resized); ahead > most {
			test.Errorf("%s: the program ran %.2f s ahead of its clock, more than %.2f", name, ahead, most)
		}
	}
}
