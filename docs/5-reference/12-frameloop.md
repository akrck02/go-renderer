# frameloop

```go
import "github.com/akrck02/go-renderer/frameloop"
```

Package frameloop holds the parts of a window's main loop that do not depend on
any window system: the fixed-step update clock, the update step itself, Settle,
which lets a capture wait for the picture to stop moving, and PaintWanted, which
tells whether a frame is painted. The desktop loop (windowloop, over GLFW), the
browser's (over a canvas) and Android's share them, so an application advances
the same way everywhere.

### Functions

| Function | |
|---|---|
| `func FollowedAtOnce(drawsOnDemand, hadInput bool) bool` | FollowedAtOnce tells whether a frame is followed by another at once, whatever the program asked for: every frame of a program that draws continuously, and a frame that had input in one that draws on demand, so what depends on where things were just laid out (the look of the control under the pointer) catches up. |
| `func NoteFrameRequest(clock *Clock, app *window.Application)` | NoteFrameRequest looks at the program's request for another frame (input.State.RequestFrame), leaving it for the loop to take, and tells the clock whether the next frame continues an animation, owed the time until it, or only answers input or a wait, owed none. |
| `func PaintWanted(app *window.Application, fresh, behind, stepped bool) bool` | PaintWanted tells whether a frame is painted. |
| `func RunUpdateStep(app *window.Application, step float64) error` | RunUpdateStep calls the application update once and clears the per-step input deltas. |
| `func Settle(nextRequest func() (time.Duration, bool), drawFrame func() error, sleep func(time.Duration)) error` | Settle draws frames while the program asks for the next one soon, so a capture shows the interface at rest rather than half way through a motion. |
| `func StepFrame(clock *Clock, app *window.Application, resized bool) (bool, error)` | StepFrame runs a frame's update steps by a Clock and tells whether any ran: as many as the time since the last frame requires, so a program's pace follows the clock and not the frame rate. |

### Clock

Clock runs Application.Update at a fixed time step, independent of the frame rate, so that simulations advance the same way on fast and slow machines. A loop runs it through StepFrame and NoteFrameRequest, which keep its rules for frames on demand, drags and resizes in one place; Step and SleepUntilNextStep are all a loop reads of it.

```go
type Clock struct {
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func NewClock(step float64) *Clock` | NewClock makes a clock of step seconds (1/60 when it is 0 or less, or not a finite number). |
| `func (clock *Clock) SleepUntilNextStep()` | SleepUntilNextStep waits until the next update step is due. |
| `func (clock *Clock) Step() float64` | Step is the clock's time step in seconds. |

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
