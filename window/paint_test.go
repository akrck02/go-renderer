package window

import (
	"testing"
	"time"
)

// A program that draws continuously draws its next frame at once, and one that draws on demand
// only after a frame that had input: the frame after it lays out what the input changed.
func TestAFrameIsFollowedAtOnceWhenContinuousOrAfterInput(test *testing.T) {
	for _, each := range []struct {
		name                    string
		drawsOnDemand, hadInput bool
		want                    bool
	}{
		{"a continuous program's frame", false, false, true},
		{"a continuous program's frame with input", false, true, true},
		{"a frame on demand with input", true, true, true},
		{"a frame on demand without input", true, false, false},
	} {
		if got := FollowedAtOnce(each.drawsOnDemand, each.hadInput); got != each.want {
			test.Errorf("%s: followed at once %v, want %v", each.name, got, each.want)
		}
	}
}

// A new surface (back from the background) is empty, and one behind its window's new size takes
// that size only once a frame is shown: each is painted even when the frame repeats the last one,
// or ran no step. A surface the system asked to see again is painted without a step, unless the
// frame repeats. Otherwise a frame is painted only when it stepped and its picture changed.
func TestAFreshOrResizedSurfaceIsPaintedEvenWhenTheFrameRepeats(test *testing.T) {
	repeats := &Application{Unchanged: func(*Application) bool { return true }}
	changes := &Application{}
	for _, each := range []struct {
		name    string
		app     *Application
		surface Surface
		stepped bool
		want    bool
	}{
		{"a fresh surface, the frame repeated", repeats, Surface{Fresh: true}, true, true},
		{"a fresh surface, no step", changes, Surface{Fresh: true}, false, true},
		{"a surface behind its window, the frame repeated", repeats, Surface{Behind: true}, true, true},
		{"an exposed surface, no step", changes, Surface{Exposed: true}, false, true},
		{"an exposed surface, the frame repeated", repeats, Surface{Exposed: true}, false, false},
		{"a step whose frame repeats", repeats, Surface{}, true, false},
		{"a step whose frame changed", changes, Surface{}, true, true},
		{"no step", changes, Surface{}, false, false},
	} {
		if got := paintWanted(each.app, each.surface, each.stepped); got != each.want {
			test.Errorf("%s: painted %v, want %v", each.name, got, each.want)
		}
	}
}

// A frame that steps but would repeat the last is not painted, and still says it stepped: the
// desktop's loop applies the program's requests after every step, painted or not.
func TestAFrameSaysItSteppedEvenWhenItsPictureRepeats(test *testing.T) {
	app := &Application{Unchanged: func(*Application) bool { return true }}
	clock := NewClock(1.0 / 60)
	painted := 0
	stepped, wasPainted, err := clock.Frame(app, Surface{Resized: true}, func() error { painted++; return nil })
	if err != nil || !stepped || wasPainted || painted != 0 {
		test.Errorf("a resized frame that repeats: stepped %v, painted %v (%d times), error %v; want a step and no paint", stepped, wasPainted, painted, err)
	}
}

// A frame on demand that its painting asks to follow (an animation that asks from Draw) is owed
// the time until the next one, as one asked for from Update is: at 20 frames a second the next
// frame runs about three steps, not the one a frame after a wait for input runs.
func TestAFrameAskedForWhilePaintingIsOwedItsTime(test *testing.T) {
	updates := 0
	app := onDemandApplication(&updates)
	clock := stoppedClock(1.0 / 60)
	paint := func() error {
		app.Input.RequestFrame(0) // the animation goes on
		return nil
	}
	frame := func(waited time.Duration) {
		clock.previous = clock.previous.Add(-waited)
		if _, _, err := clock.Frame(app, Surface{}, paint); err != nil {
			test.Fatal(err)
		}
		app.Input.Feed().TakeFrameRequest() // the loop takes the request once the frame is shown
	}
	frame(0)
	updates = 0
	frame(framesTwentyASecond)
	if updates < 2 {
		test.Errorf("the frame after one whose painting asked for it ran %d steps, want the 3 of its %v", updates, framesTwentyASecond)
	}
}
