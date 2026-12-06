package frameloop

import (
	"math"
	"testing"
	"time"
)

// Hunter q, round 115: window.Options.FixedStepSeconds says "0 is 1/60 of a second", and NewClock
// takes any step at or below 0 as 1/60. A step worked out by the program (0/0 for a rate it has
// not read yet) can be NaN.

// A step that is not a number runs the program at 1/60 of a second, as 0 does: Update still runs.
func TestAStepThatIsNotANumberRunsAtTheDefaultStep(test *testing.T) {
	test.Skip("hunter: NewClock keeps a NaN step (NaN <= 0 is false), so Advance never runs Update (accumulated >= NaN is false) and the program never moves (severity 1, pre-existing)")
	updates := 0
	app := countingApplication(&updates)
	clock := NewClock(math.NaN())
	clock.previous = time.Now().Add(-time.Second)
	if err := clock.Advance(app); err != nil {
		test.Fatal(err)
	}
	if clock.Step() != 1.0/60 || updates == 0 {
		test.Errorf("a NaN step is %v and a quarter of a second ran %d updates", clock.Step(), updates)
	}
}
