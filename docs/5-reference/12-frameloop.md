# frameloop

```go
import "github.com/akrck02/go-renderer/frameloop"
```

Package frameloop holds the parts of a window's main loop that do not depend
on any window system: the fixed-step update clock, the update step itself, and
Settle, which lets a capture wait for the picture to stop moving. The desktop
loop (windowloop, over GLFW), the browser's (over a canvas) and Android's share
them, so an application advances the same way everywhere.

### Functions

| Function | |
|---|---|
| `func NoteFrameRequest(clock Stepper, app *window.Application)` | NoteFrameRequest looks at the program's request for another frame (input.State.RequestFrame), leaving it for the loop to take, and tells the clock whether the next frame continues an animation, owed the time until it, or only answers input or a wait, owed none. |
| `func PaintWanted(app *window.Application, fresh, behind, stepped bool) bool` | PaintWanted tells whether a frame is painted. |
| `func RunUpdateStep(app *window.Application, step float64) error` | RunUpdateStep calls the application update once and clears the per-step input deltas. |
| `func Settle(nextRequest func() (time.Duration, bool), drawFrame func() error, sleep func(time.Duration)) error` | Settle draws frames while the program asks for the next one soon, so a capture shows the interface at rest rather than half way through a motion. |
| `func StepFrame(clock Stepper, app *window.Application, resized bool) (bool, error)` | StepFrame runs a frame's update steps and tells whether any ran: as many as the time since the last frame requires, so a program's pace follows the clock and not the frame rate. |

### Clock

Clock runs Application.Update at a fixed time step, independent of the frame rate, so that simulations advance the same way on fast and slow machines.

```go
type Clock struct {
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func NewClock(step float64) *Clock` | NewClock makes a clock of step seconds (1/60 when it is 0 or less, or not a finite number). |
| `func (clock *Clock) Advance(app *window.Application) error` | Advance runs as many update steps as the elapsed time requires (at most mostSecondsCaughtUp worth, so a stall does not trigger a long catch-up). |
| `func (clock *Clock) BorrowStep(app *window.Application) error` | BorrowStep runs one update step now, taken from the time of the next one: for a frame that has to be laid out again (the window changed size) before a step is due. |
| `func (clock *Clock) BorrowStepOwingAtMost(app *window.Application, mostOwedSeconds float64) error` | BorrowStepOwingAtMost runs one update step now, taken from the time of the next ones, unless more than mostOwedSeconds of borrowed steps is owed already: then it does nothing. |
| `func (clock *Clock) ForgiveDebtLongerThanAStep()` | ForgiveDebtLongerThanAStep stops paying back the borrowed steps owed when they are more than one, as a drag leaves them: the program goes on at its pace, that far ahead of its clock, and the next drag may borrow only what is left of the cap. |
| `func (clock *Clock) NextFrameAnswersInput(answersInput bool)` | NextFrameAnswersInput tells the clock whether the next frame comes only for input: the program draws on demand and asked for none. |
| `func (clock *Clock) SleepUntilNextStep()` | SleepUntilNextStep waits until the next update step is due. |
| `func (clock *Clock) Step() float64` | Step is the clock's time step in seconds. |
| `func (clock *Clock) StepOnce(app *window.Application) error` | StepOnce runs exactly one update step and restarts the clock from now, forgetting the time that passed. |
| `func (clock *Clock) Steps() int` | Steps is the number of update steps run so far. |
| `func (clock *Clock) UntilNextStep() time.Duration` | UntilNextStep is how long until the next update step is due. |

### FrameCap

FrameCap keeps a drawing thread to at most one frame per Interval (Android's Options.MaxFramesPerSecond). It is plain Go, without the window system, so its rule is tested on any computer.

```go
type FrameCap struct {
	Interval time.Duration // between the starts of two frames
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func (limit *FrameCap) Begin(now time.Time) bool` | Begin tells whether a frame may begin at now, and if so counts it. |
| `func (limit *FrameCap) Wait(now time.Time) time.Duration` | Wait is how long, from now, until the next frame may begin: zero or less when it may now. |

### FrameSchedule

FrameSchedule is when a drawing thread draws next: as soon as the cap lets it (Asked: input came, the program called Wake, or a frame was not the last one wanted), at a time the program asked for (Feed.RequestFrame with a delay), or not until something happens.

```go
type FrameSchedule struct {
	Asked bool
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func (schedule *FrameSchedule) Arrive(now time.Time)` | Arrive turns a frame asked for at a time that has come into one asked for now. |
| `func (schedule *FrameSchedule) RequestAt(at time.Time)` | RequestAt asks for a frame at a time: of two requests, the earlier stands. |
| `func (schedule *FrameSchedule) Wait(now time.Time, limit *FrameCap) (time.Duration, bool)` | Wait is how long, from now, the drawing thread may sleep before its next frame is due, and false when none is: it sleeps until something happens. |

### Stepper

Stepper is a clock a loop steps a program with: a Clock, or a test's that keeps time without waiting for it.

```go
type Stepper interface {
	Advance(app *window.Application) error
	BorrowStepOwingAtMost(app *window.Application, mostOwedSeconds float64) error
	ForgiveDebtLongerThanAStep()
	NextFrameAnswersInput(answersInput bool)
	UntilNextStep() time.Duration
	Steps() int
}
```

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
