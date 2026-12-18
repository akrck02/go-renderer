package window

import (
	"math"
	"time"

	"github.com/akrck02/go-renderer/input"
)

// Clock runs Application.Update at a fixed time step, independent of the frame rate, so that
// simulations advance the same way on fast and slow machines. A loop runs each frame through
// Frame, which keeps its rules for frames on demand, drags and resizes in one place. Step and
// SleepUntilNextStep are all a loop reads of it.
type Clock struct {
	step        float64
	now         func() time.Time // time.Now; a test stops it, to count only the time it simulates
	previous    time.Time
	accumulated float64
	steps       int // update steps run so far
	// forgiven is how far ahead of its clock the program runs by the debts forgiven after drags,
	// less what stalls have since left it behind; borrowing for a drag counts it as owed
	forgiven float64
	// unsnapped is the time the frames snapped to one step (snapToStep) have left out, given back
	// once it is more than a jitter, so a display a little slower or faster than the steps still
	// keeps the clock's pace
	unsnapped float64
	// waitedForInput tells that the last frame was of a program on demand that asked for no other:
	// the time until this frame was spent waiting for input, with nothing moving, and is not owed
	waitedForInput bool
}

// NewClock makes a clock of step seconds (1/60 when it is 0 or less, or not a finite number).
func NewClock(step float64) *Clock {
	if !(step > 0) || math.IsInf(step, 1) { // NaN compares false: a step worked out from 0/0 is one too
		step = 1.0 / 60
	}
	return &Clock{step: step, now: time.Now, previous: time.Now()}
}

// Step is the clock's time step in seconds.
func (clock *Clock) Step() float64 { return clock.step }

// mostSecondsCaughtUp is the most time one frame's steps make up for: after a stall, or a long
// idle of a program that draws on demand, the program goes on from where it was instead of
// running seconds of steps in a burst.
const mostSecondsCaughtUp = 0.25

// vsyncJitterSeconds is how far from a step apart a display's frames come when they are meant to
// be one step apart: the loop wakes a little early or late after each vsync.
const vsyncJitterSeconds = 0.001

// mostStepsPerFrame is the most update steps one frame runs. Only a step far shorter than any
// program means (nanoseconds given as seconds) reaches it; the time left over is dropped, as a
// stall's is, so the frame ends.
const mostStepsPerFrame = 1000

// advance runs as many update steps as the elapsed time requires (at most mostSecondsCaughtUp
// worth, so a stall does not trigger a long catch-up, and at most mostStepsPerFrame). A frame
// about one step after the last runs one (snapToStep). After a wait for input
// (noteFrameRequest), the time only pays back what is owed: a program idle on demand had
// nothing moving, and a press after 400 ms of it ran 14 steps where one answers it.
func (clock *Clock) advance(app *Application) error {
	now := clock.now()
	elapsed := now.Sub(clock.previous).Seconds()
	clock.previous = now
	credit := clock.snapToStep(min(elapsed, mostSecondsCaughtUp))
	if clock.waitedForInput {
		credit = min(credit, max(-clock.accumulated, 0))
	}
	clock.accumulated += credit
	clock.forgiven = max(clock.forgiven-max(elapsed-mostSecondsCaughtUp, 0), 0) // a stall's dropped time takes back the lead
	for stepsThisFrame := 0; clock.accumulated >= clock.step; stepsThisFrame++ {
		if stepsThisFrame == mostStepsPerFrame {
			clock.accumulated = 0
			break
		}
		if err := RunUpdateStep(app, clock.step); err != nil {
			return err
		}
		clock.accumulated -= clock.step
		clock.steps++
	}
	return nil
}

// snapToStep counts a frame that came within vsyncJitterSeconds of one step as exactly one step,
// so a display's jitter never runs no step one frame and two the next. The time it leaves out
// is kept in unsnapped and given back once it is more than a jitter: the jitter of frames a step
// apart cancels out there, and a real difference of pace still reaches the clock.
func (clock *Clock) snapToStep(credit float64) float64 {
	if math.Abs(credit-clock.step) > vsyncJitterSeconds {
		return credit
	}
	clock.unsnapped += credit - clock.step
	if math.Abs(clock.unsnapped) <= vsyncJitterSeconds {
		return clock.step
	}
	credit, clock.unsnapped = clock.step+clock.unsnapped, 0
	return credit
}

// stepFrame runs a frame's update steps by the clock and tells whether any ran: as many as the time
// since the last frame requires, so a program's pace follows the clock and not the frame rate.
// When none is due, a frame that needs one now borrows it from the next steps' time:
//
//   - A frame of a new size (resized), so a layout made in Update is made for the size it is drawn
//     at. A window dragged in split screen changes size on frame after frame, faster than steps
//     come at 120 frames a second, so these borrow while less than mostSecondsCaughtUp is owed:
//     the program runs at most that far ahead of its clock. Once the size stops changing, a
//     debt of more than a step is forgiven, not paid back: paying it ran no step for a quarter
//     of a second after every drag, the picture still and a click unanswered. The program stays
//     as far ahead as a stall leaves it behind, which the cap already allows.
//   - Any frame of a program that draws on demand, which comes only when input or the program
//     asked for it, one step at a time. One that finds a step still owed runs none, and asks for
//     the frame again when the next step is due: an animating program on demand, which asks for
//     every next frame, keeps the clock's pace too, where one step a frame ran it at a third of
//     its pace at 20 frames a second and 2.4 times too fast at 144. A frame after a wait for
//     input, when the program asked for no frame or for one a wait ahead (shortestWait or more: a
//     caret's blink), is owed no time: it runs the one step borrowed. The loops look again once
//     the frame is drawn (noteFrameRequest), so a request made in Draw counts too.
func (clock *Clock) stepFrame(app *Application, resized bool) (bool, error) {
	if !resized {
		clock.forgiveDebtLongerThanAStep()
	}
	before := clock.steps
	if err := clock.advance(app); err != nil {
		return false, err
	}
	if clock.steps == before && (resized || app.DrawOnDemand) {
		mostOwed := 0.0
		if resized {
			mostOwed = mostSecondsCaughtUp
		}
		if err := clock.borrowStepOwingAtMost(app, mostOwed); err != nil {
			return false, err
		}
	}
	stepped := clock.steps > before
	clock.noteFrameRequest(app)
	if !stepped && app.DrawOnDemand && app.Input != nil {
		app.Input.RequestFrame(clock.untilNextStep())
	}
	return stepped, nil
}

// shortestWait is the nearest a frame asked for can be and still be a wait, not the next frame
// of an animation: an animation asks for its next frame within a few frames' time (16 ms for an
// easing, 33 ms at 30 frames a second), a caret's blink or a tooltip half a second ahead.
const shortestWait = 100 * time.Millisecond

// noteFrameRequest looks at the program's request for another frame (input.State.RequestFrame),
// leaving it for the loop to take, and tells the clock whether the next frame continues an
// animation, owed the time until it, or only answers input or a wait, owed none. stepFrame calls
// it after the steps, and Frame again once the frame is drawn, before the loop takes the request,
// so a frame asked for from Draw counts as one asked for from Update.
func (clock *Clock) noteFrameRequest(app *Application) {
	onDemand := app.DrawOnDemand && app.Input != nil
	clock.waitedForInput = onDemand && !animating(app.Input)
}

// animating tells whether the program asked for a frame sooner than shortestWait, leaving the
// request for the loop to take. It judges the delay the program asked for, not the time left of
// it: a wait asked just over shortestWait ahead is still a wait once the step that asked has run
// a few milliseconds on.
func animating(state *input.State) bool {
	delay, asked := state.Feed().AskedFrameDelay()
	return asked && delay < shortestWait
}

// borrowStepOwingAtMost runs one update step now, taken from the time of the next ones, unless more
// than mostOwedSeconds of borrowed steps is owed already: then it does nothing. It is for a frame
// that has to be laid out again (the window changed size) before a step is due; with 0 it borrows
// one step at a time, so a window resized faster than the steps come never runs the world ahead
// of the time that passed. A debt forgiven
// after a drag (forgiveDebtLongerThanAStep) still counts as owed here, unless mostOwedSeconds is
// 0, a frame on demand's one step. advance runs no step until what is owed is paid back, so the
// program is never further ahead of its clock than mostOwedSeconds and one step, however many
// drags come and go.
func (clock *Clock) borrowStepOwingAtMost(app *Application, mostOwedSeconds float64) error {
	owed := -clock.accumulated
	if mostOwedSeconds > 0 {
		owed += clock.forgiven
	}
	if owed > mostOwedSeconds {
		return nil
	}
	if err := RunUpdateStep(app, clock.step); err != nil {
		return err
	}
	clock.accumulated -= clock.step
	clock.steps++
	return nil
}

// forgiveDebtLongerThanAStep stops paying back the borrowed steps owed when they are more than
// one, as a drag leaves them: the program goes on at its pace, that far ahead of its clock, and
// the next drag may borrow only what is left of the cap. One step owed, as a frame on demand
// leaves it, is still paid back.
func (clock *Clock) forgiveDebtLongerThanAStep() {
	if owed := -clock.accumulated; owed > clock.step {
		clock.forgiven += owed
		clock.accumulated = 0
	}
}

// untilNextStep is how long until the next update step is due.
func (clock *Clock) untilNextStep() time.Duration {
	elapsed := clock.now().Sub(clock.previous).Seconds()
	wait := clock.step - clock.accumulated - elapsed
	if wait <= 0 {
		return 0
	}
	return time.Duration(wait * float64(time.Second))
}

// SleepUntilNextStep waits until the next update step is due.
func (clock *Clock) SleepUntilNextStep() {
	if wait := clock.untilNextStep(); wait > 0 {
		time.Sleep(wait)
	}
}

// RunUpdateStep calls the application update once and clears the per-step input deltas.
func RunUpdateStep(app *Application, step float64) error {
	if app.Update != nil {
		if err := app.Update(app, step); err != nil {
			return err
		}
	}
	if app.Input != nil {
		app.Input.Feed().EndFrame()
	}
	return nil
}
