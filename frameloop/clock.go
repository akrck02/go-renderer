// Package frameloop holds the parts of a window's main loop that do not depend on any window
// system: the fixed-step update clock, the update step itself, Settle, which lets a capture wait
// for the picture to stop moving, and PaintWanted, which tells whether a frame is painted. The
// desktop loop (windowloop, over GLFW), the browser's
// (over a canvas) and Android's share them, so an application advances the same way everywhere.
package frameloop

import (
	"math"
	"time"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
)

// Clock runs Application.Update at a fixed time step, independent of the frame rate, so that
// simulations advance the same way on fast and slow machines.
type Clock struct {
	step        float64
	previous    time.Time
	accumulated float64
	steps       int // update steps run so far
	// forgiven is how far ahead of its clock the program runs by the debts forgiven after drags,
	// less what stalls have since left it behind; borrowing for a drag counts it as owed
	forgiven float64
	// waitedForInput tells that the last frame was of a program on demand that asked for no other:
	// the time until this frame was spent waiting for input, with nothing moving, and is not owed
	waitedForInput bool
}

// NewClock makes a clock of step seconds (1/60 when it is 0 or less, or not a finite number).
func NewClock(step float64) *Clock {
	if !(step > 0) || math.IsInf(step, 1) { // NaN compares false: a step worked out from 0/0 is one too
		step = 1.0 / 60
	}
	return &Clock{step: step, previous: time.Now()}
}

// Step is the clock's time step in seconds.
func (clock *Clock) Step() float64 { return clock.step }

// Steps is the number of update steps run so far.
func (clock *Clock) Steps() int { return clock.steps }

// mostSecondsCaughtUp is the most time one frame's steps make up for: after a stall, or a long
// idle of a program that draws on demand, the program goes on from where it was instead of
// running seconds of steps in a burst.
const mostSecondsCaughtUp = 0.25

// Advance runs as many update steps as the elapsed time requires (at most mostSecondsCaughtUp
// worth, so a stall does not trigger a long catch-up). After a wait for input
// (NextFrameAnswersInput), the time only pays back what is owed: a program idle on demand had
// nothing moving, and a press after 400 ms of it ran 14 steps where one answers it.
func (clock *Clock) Advance(app *window.Application) error {
	elapsed := time.Since(clock.previous).Seconds()
	clock.previous = time.Now()
	credit := math.Min(elapsed, mostSecondsCaughtUp)
	if clock.waitedForInput {
		credit = math.Min(credit, max(-clock.accumulated, 0))
	}
	clock.accumulated += credit
	clock.forgiven = max(clock.forgiven-max(elapsed-mostSecondsCaughtUp, 0), 0) // a stall's dropped time takes back the lead
	for clock.accumulated >= clock.step {
		if err := RunUpdateStep(app, clock.step); err != nil {
			return err
		}
		clock.accumulated -= clock.step
		clock.steps++
	}
	return nil
}

// StepOnce runs exactly one update step and restarts the clock from now, forgetting the time
// that passed.
//
// Deprecated: the loops step by StepFrame, whose pace follows the clock; one step a frame made a
// program's pace follow the frame rate instead.
func (clock *Clock) StepOnce(app *window.Application) error {
	clock.previous, clock.accumulated = time.Now(), 0
	clock.steps++
	return RunUpdateStep(app, clock.step)
}

// stepper is a clock a loop steps a program with: a Clock, or a test's that keeps time without
// waiting for it.
type stepper interface {
	Advance(app *window.Application) error
	BorrowStepOwingAtMost(app *window.Application, mostOwedSeconds float64) error
	ForgiveDebtLongerThanAStep()
	NextFrameAnswersInput(answersInput bool)
	UntilNextStep() time.Duration
	Steps() int
}

// StepFrame runs a frame's update steps by a Clock and tells whether any ran: as many as the time
// since the last frame requires, so a program's pace follows the clock and not the frame rate.
// (The clock's type is stepper so this package's tests can pass one that keeps time without
// waiting for it; a loop passes a *Clock.) When none is
// due, a frame that needs one now borrows it from the next steps' time:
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
//     the frame is drawn (NoteFrameRequest), so a request made in Draw counts too.
func StepFrame(clock stepper, app *window.Application, resized bool) (bool, error) {
	if !resized {
		clock.ForgiveDebtLongerThanAStep()
	}
	before := clock.Steps()
	if err := clock.Advance(app); err != nil {
		return false, err
	}
	if clock.Steps() == before && (resized || app.DrawOnDemand) {
		mostOwed := 0.0
		if resized {
			mostOwed = mostSecondsCaughtUp
		}
		if err := clock.BorrowStepOwingAtMost(app, mostOwed); err != nil {
			return false, err
		}
	}
	stepped := clock.Steps() > before
	NoteFrameRequest(clock, app)
	if !stepped && app.DrawOnDemand && app.Input != nil {
		app.Input.RequestFrame(clock.UntilNextStep())
	}
	return stepped, nil
}

// shortestWait is the nearest a frame asked for can be and still be a wait, not the next frame
// of an animation: an animation asks for its next frame within a few frames' time (16 ms for an
// easing, 33 ms at 30 frames a second), a caret's blink or a tooltip half a second ahead.
const shortestWait = 100 * time.Millisecond

// NoteFrameRequest looks at the program's request for another frame (input.State.RequestFrame),
// leaving it for the loop to take, and tells the clock (a *Clock) whether the next frame continues an
// animation, owed the time until it, or only answers input or a wait, owed none. StepFrame calls
// it after the steps; a loop calls it again once the frame is drawn, before it takes the request,
// so a frame asked for from Draw counts as one asked for from Update.
func NoteFrameRequest(clock stepper, app *window.Application) {
	onDemand := app.DrawOnDemand && app.Input != nil
	clock.NextFrameAnswersInput(onDemand && !animating(app.Input))
}

// animating tells whether the program asked for a frame sooner than shortestWait, leaving the
// request for the loop to take.
func animating(state *input.State) bool {
	delay, asked := state.Feed().TakeFrameRequest()
	if !asked {
		return false
	}
	state.RequestFrame(delay)
	return delay < shortestWait
}

// NextFrameAnswersInput tells the clock whether the next frame comes only for input: the program
// draws on demand and asked for none. Advance then counts the time until it as waited, not owed.
func (clock *Clock) NextFrameAnswersInput(answersInput bool) { clock.waitedForInput = answersInput }

// BorrowStep runs one update step now, taken from the time of the next one: for a frame that has
// to be laid out again (the window changed size) before a step is due. It borrows one step at a
// time: while a borrowed step is still owed it does nothing, so a window resized faster than the
// steps come never runs the world ahead of the time that passed.
func (clock *Clock) BorrowStep(app *window.Application) error {
	return clock.BorrowStepOwingAtMost(app, 0)
}

// BorrowStepOwingAtMost runs one update step now, taken from the time of the next ones, unless more
// than mostOwedSeconds of borrowed steps is owed already: then it does nothing. A debt forgiven
// after a drag (ForgiveDebtLongerThanAStep) still counts as owed here, unless mostOwedSeconds is
// 0, a frame on demand's one step. Advance runs no step until what is owed is paid back, so the
// program is never further ahead of its clock than mostOwedSeconds and one step, however many
// drags come and go.
func (clock *Clock) BorrowStepOwingAtMost(app *window.Application, mostOwedSeconds float64) error {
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

// ForgiveDebtLongerThanAStep stops paying back the borrowed steps owed when they are more than
// one, as a drag leaves them: the program goes on at its pace, that far ahead of its clock, and
// the next drag may borrow only what is left of the cap. One step owed, as a frame on demand
// leaves it, is still paid back.
func (clock *Clock) ForgiveDebtLongerThanAStep() {
	if owed := -clock.accumulated; owed > clock.step {
		clock.forgiven += owed
		clock.accumulated = 0
	}
}

// UntilNextStep is how long until the next update step is due.
func (clock *Clock) UntilNextStep() time.Duration {
	elapsed := time.Since(clock.previous).Seconds()
	wait := clock.step - clock.accumulated - elapsed
	if wait <= 0 {
		return 0
	}
	return time.Duration(wait * float64(time.Second))
}

// SleepUntilNextStep waits until the next update step is due.
func (clock *Clock) SleepUntilNextStep() {
	if wait := clock.UntilNextStep(); wait > 0 {
		time.Sleep(wait)
	}
}

// RunUpdateStep calls the application update once and clears the per-step input deltas.
func RunUpdateStep(app *window.Application, step float64) error {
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
