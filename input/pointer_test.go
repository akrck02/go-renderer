package input

import (
	"testing"
	"time"
)

func click(state *State, button MouseButton) {
	state.Feed().SetButton(button, true)
	state.Feed().SetButton(button, false)
}

func TestButtonEdgesLastOneStep(test *testing.T) {
	state := NewState()
	state.Feed().SetButton(MouseLeft, true)
	if !state.ButtonPressed(MouseLeft) || state.ButtonReleased(MouseLeft) || !state.Button(MouseLeft) {
		test.Fatal("a press is seen as pressed and held")
	}
	state.Feed().EndFrame()
	if state.ButtonPressed(MouseLeft) || !state.Button(MouseLeft) {
		test.Fatal("the press lasts one step; the button stays held")
	}
	state.Feed().SetButton(MouseLeft, false)
	if !state.ButtonReleased(MouseLeft) || state.Button(MouseLeft) {
		test.Fatal("letting go is seen as released")
	}
}

// A release of a button that was never pressed (its press came before the window had the focus)
// presses nothing, releases nothing and holds nothing.
func TestAReleaseOfAButtonNeverPressedIsIgnored(test *testing.T) {
	state := NewState()
	state.Feed().SetButton(MouseLeft, false)
	if state.ButtonPressed(MouseLeft) || state.ButtonReleased(MouseLeft) || state.Button(MouseLeft) {
		test.Error("a release of a button never pressed is seen")
	}
}

func TestAButtonPressedAndLetGoWithinOneStepIsPressedAndReleased(test *testing.T) {
	state := NewState()
	click(state, MouseLeft)
	if !state.ButtonPressed(MouseLeft) || !state.ButtonReleased(MouseLeft) || state.Button(MouseLeft) {
		test.Fatal("a press and a release in the same step are both seen")
	}
}

func TestQuickClicksInOnePlaceCountAsDoubleAndTriple(test *testing.T) {
	state, clock := newStateWithClock()
	state.Feed().MoveCursor(100, 100)
	click(state, MouseLeft)
	if state.Clicks(MouseLeft) != 1 {
		test.Fatalf("first click, got %d", state.Clicks(MouseLeft))
	}
	state.Feed().EndFrame()
	clock.now = clock.now.Add(200 * time.Millisecond)
	state.Feed().MoveCursor(102, 101)
	click(state, MouseLeft)
	if state.Clicks(MouseLeft) != 2 {
		test.Fatalf("a second click soon after, close by, makes a double click; got %d", state.Clicks(MouseLeft))
	}
	state.Feed().EndFrame()
	clock.now = clock.now.Add(200 * time.Millisecond)
	click(state, MouseLeft)
	if state.Clicks(MouseLeft) != 3 {
		test.Fatalf("triple click, got %d", state.Clicks(MouseLeft))
	}
	state.Feed().EndFrame()
	if state.Clicks(MouseLeft) != 0 {
		test.Fatal("no press this step, no clicks")
	}
}

func TestSlowOrDistantClicksStartAgain(test *testing.T) {
	state, clock := newStateWithClock()
	click(state, MouseLeft)
	state.Feed().EndFrame()
	clock.now = clock.now.Add(time.Second)
	click(state, MouseLeft)
	if state.Clicks(MouseLeft) != 1 {
		test.Fatal("too slow for a double click")
	}
	state.Feed().EndFrame()
	clock.now = clock.now.Add(100 * time.Millisecond)
	state.Feed().MoveCursor(50, 0)
	click(state, MouseLeft)
	if state.Clicks(MouseLeft) != 1 {
		test.Fatal("too far for a double click")
	}
	state.Feed().EndFrame()
	clock.now = clock.now.Add(100 * time.Millisecond)
	click(state, MouseRight)
	if state.Clicks(MouseRight) != 1 {
		test.Fatal("another button starts a new count")
	}
}

// A click is a release near where the button went down, whatever the last step did: the end of a
// drag that paused before the release is no click, and a hand's small tremble still is one.
func TestAClickIsAReleaseWhereTheButtonWentDown(test *testing.T) {
	for _, example := range []struct {
		name    string
		path    [][2]float64 // where the pointer goes, one step each, while the button is held
		clicked bool
	}{
		{"still", nil, true},
		{"a tremble of 3 pixels", [][2]float64{{103, 98}}, true},
		{"a drag that pauses before the release", [][2]float64{{150, 120}, {200, 140}, {200, 140}}, false},
		{"a drag back to where it began", [][2]float64{{160, 100}, {100, 100}}, false},
	} {
		state := NewState()
		feed := state.Feed()
		feed.MoveCursor(100, 100)
		feed.SetButton(MouseLeft, true)
		feed.EndFrame()
		for _, point := range example.path {
			feed.MoveCursor(point[0], point[1])
			feed.EndFrame()
		}
		feed.SetButton(MouseLeft, false)
		if state.Clicked(MouseLeft) != example.clicked || !state.ButtonReleased(MouseLeft) {
			test.Errorf("%s: Clicked says %v, want %v", example.name, state.Clicked(MouseLeft), example.clicked)
		}
		feed.EndFrame()
		if state.Clicked(MouseLeft) {
			test.Errorf("%s: the click is still there a step later", example.name)
		}
	}
}

// A release the person did not make is no click: the window losing the focus, or a second finger
// turning a tap into a pinch.
func TestAReleaseTheSystemMakesIsNoClick(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.MoveCursor(100, 100)
	feed.SetButton(MouseLeft, true)
	feed.ReleaseEverything()
	if !state.ButtonReleased(MouseLeft) || state.Clicked(MouseLeft) {
		test.Errorf("losing the focus with the button held: released %v, clicked %v; want released, no click",
			state.ButtonReleased(MouseLeft), state.Clicked(MouseLeft))
	}
	feed.EndFrame()
	var pointer TouchPointer
	pointer.Begin(state, 1, 100, 100, 1)
	pointer.Begin(state, 2, 300, 100, 1) // the second finger of a pinch
	if !state.ButtonReleased(MouseLeft) || state.Clicked(MouseLeft) {
		test.Errorf("a second finger down: released %v, clicked %v; want released, no click",
			state.ButtonReleased(MouseLeft), state.Clicked(MouseLeft))
	}
	feed.EndFrame()
	pointer.End(state, 2, 300, 100, 1)
	pointer.End(state, 1, 100, 100, 1)
	pointer.Begin(state, 3, 100, 100, 1)
	pointer.End(state, 3, 102, 101, 1)
	if !state.Clicked(MouseLeft) {
		test.Error("a tap after the pinch is no click")
	}
}

// A press after a drag starts a new run of clicks, even where the last press was: the drag was
// no click, so it cannot be the first of a double click.
func TestAPressAfterADragIsAFirstClick(test *testing.T) {
	now := time.Unix(0, 0)
	state := NewState()
	state.Now = func() time.Time { return now }
	feed := state.Feed()
	feed.MoveCursor(100, 100)
	feed.SetButton(MouseLeft, true)
	feed.MoveCursor(160, 100)
	feed.MoveCursor(100, 100)
	feed.SetButton(MouseLeft, false)
	feed.EndFrame()
	now = now.Add(100 * time.Millisecond)
	feed.SetButton(MouseLeft, true)
	if clicks := state.Clicks(MouseLeft); clicks != 1 {
		test.Errorf("a press 0.1 s after a drag back to it is click %d, want 1", clicks)
	}
}

// A press and its release within one step (a quick tap on a slow frame) is a click, and the end
// of a drag within one step is not.
func TestAPressAndReleaseInOneStepIsAClickUnlessItDragged(test *testing.T) {
	for _, example := range []struct {
		name    string
		release [2]float64
		clicked bool
	}{
		{"in place", [2]float64{100, 100}, true},
		{"after a drag", [2]float64{180, 100}, false},
	} {
		state := NewState()
		feed := state.Feed()
		feed.MoveCursor(100, 100)
		feed.EndFrame()
		feed.SetButton(MouseLeft, true)
		feed.MoveCursor(example.release[0], example.release[1])
		feed.SetButton(MouseLeft, false)
		if state.Clicked(MouseLeft) != example.clicked {
			test.Errorf("%s: Clicked says %v, want %v", example.name, state.Clicked(MouseLeft), example.clicked)
		}
	}
}

// Each button keeps its own place: the left button dragged far does not stop the right one,
// pressed where the drag ended, from clicking, and the right one's click does not make the
// left one's release a click.
func TestTwoButtonsAreClickedEachFromWhereItWentDown(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.MoveCursor(100, 100)
	feed.SetButton(MouseLeft, true)
	feed.EndFrame()
	feed.MoveCursor(300, 200)
	feed.EndFrame()
	feed.SetButton(MouseRight, true)
	feed.EndFrame()
	feed.SetButton(MouseRight, false)
	if !state.Clicked(MouseRight) {
		test.Error("the right button, pressed and let go in place during a left drag, is no click")
	}
	feed.SetButton(MouseLeft, false)
	if state.Clicked(MouseLeft) {
		test.Error("the left button's drag is a click")
	}
}

// The distance is in window coordinates, which are fractional on a scaled screen (a desktop's
// content scale, a browser's CSS pixels): up to ClickDistancePixels is a click, past it is not.
func TestAClickAllowsUpToItsDistanceInFractionsOfAPixel(test *testing.T) {
	for _, example := range []struct {
		wander  float64
		clicked bool
	}{{0.5, true}, {ClickDistancePixels - 0.01, true}, {ClickDistancePixels, true}, {ClickDistancePixels + 0.01, false}} {
		state := NewState()
		feed := state.Feed()
		feed.MoveCursor(100.25, 100.75)
		feed.SetButton(MouseLeft, true)
		feed.EndFrame()
		feed.MoveCursor(100.25+example.wander, 100.75-example.wander)
		feed.SetButton(MouseLeft, false)
		if state.Clicked(MouseLeft) != example.clicked {
			test.Errorf("a wander of %v pixels: Clicked says %v, want %v", example.wander, state.Clicked(MouseLeft), example.clicked)
		}
	}
}

// A press that comes before the window knows where the pointer is (a window opened under a still
// pointer, clicked to give it the focus) is still a click when the first position, reported while
// the button is held, is where it was pressed: Clicked measures from that first position, not from
// the cursor's zero place, which would read the report as a drag.
func TestAPressBeforeAnyPositionIsMeasuredFromTheFirstOne(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.SetButton(MouseLeft, true)
	feed.EndFrame()
	feed.MoveCursor(400, 300)
	feed.EndFrame()
	feed.SetButton(MouseLeft, false)
	if !state.Clicked(MouseLeft) {
		test.Error("a still click whose first position came while the button was held is no click")
	}
}

// CursorX's comment promises that a program may write it and that this moves no pointer, and the
// movement now counts from where the pointer was. A press still takes the place it went down from
// CursorX: after a program wrote the cursor elsewhere, a press where the pointer is and a release
// one pixel on read as a drag from the written place, and the click is lost. A click is where the
// pointer pressed and let go, whatever a program wrote.
func TestAClickIsWhereThePointerPressedWhateverAProgramWrote(test *testing.T) {
	state := NewState()
	state.Feed().MoveCursor(400, 300)
	state.Feed().EndFrame()
	state.CursorX, state.CursorY = 0, 0 // the program puts the cursor somewhere else
	state.Feed().SetButton(MouseLeft, true)
	state.Feed().MoveCursor(401, 300)
	state.Feed().SetButton(MouseLeft, false)
	if !state.Clicked(MouseLeft) {
		test.Error("a press and a release one pixel on, where the pointer was, made no click")
	}
}

// A right click and then a left-button drag, all within one step (a frame that took long to
// draw, a viewer that waits for input): the left button goes down where the right one clicked,
// the pointer moves far, and the left button is let go there. That release ends a drag, not a
// click: a program would otherwise act at once on what it meant to drag.
func TestALeftDragRightAfterARightClickInOneStepIsNoClick(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.MoveCursor(100, 100)
	feed.EndFrame()
	feed.SetButton(MouseRight, true) // a right click
	feed.SetButton(MouseRight, false)
	feed.SetButton(MouseLeft, true) // then a drag with the left button, from the same place
	feed.MoveCursor(300, 250)
	feed.SetButton(MouseLeft, false)
	if state.Clicked(MouseLeft) {
		test.Errorf("a left release 250 pixels from where it went down reads as a click, with the pointer at (%v, %v)",
			state.CursorX, state.CursorY)
	}
}

// Cancelling a button that is not held changes nothing: a backend that cancels whatever its
// device may hold (a system's cancel event, a lost focus) does not turn the click before into a
// drag, so the next press still makes a double click.
func TestCancellingAButtonNotHeldKeepsTheNextPressADoubleClick(test *testing.T) {
	state := NewState()
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	state.Now = func() time.Time { return at }
	feed := state.Feed()
	feed.MoveCursor(100, 100)
	feed.SetButton(MouseLeft, true)
	feed.SetButton(MouseLeft, false)
	feed.EndFrame()
	feed.CancelButton(MouseLeft)
	feed.EndFrame()
	at = at.Add(MultiClickInterval / 2)
	feed.SetButton(MouseLeft, true)
	if clicks := state.Clicks(MouseLeft); clicks != 2 {
		test.Fatalf("the second press after a cancel of nothing counts %d clicks, want 2", clicks)
	}
}

// CancelButton takes any button, as SetButton does: one the state does not know is ignored.
func TestCancellingAButtonTheStateDoesNotKnowIsIgnored(test *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("CancelButton(MouseButton(99)) panicked: %v", recovered)
		}
	}()
	state := NewState()
	state.Feed().SetButton(MouseButton(99), false)
	state.Feed().CancelButton(MouseButton(99))
}

// The mouse is fed on every move and read on every frame, so neither may allocate.
func TestFeedingAndReadingTheMouseAllocatesNothing(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	allocations := allocationsAfterWarmUp(state, func() {
		feed.MoveCursor(10, 20)
		feed.SetButton(MouseLeft, true)
		feed.MoveCursor(11, 20)
		feed.SetButton(MouseLeft, false)
		feed.CancelButton(MouseRight)
		feed.AddScroll(1)
		feed.AddHorizontalScroll(-1)
		_ = state.Button(MouseLeft) && state.ButtonPressed(MouseLeft) && state.ButtonReleased(MouseLeft)
		_ = state.Clicked(MouseLeft)
		_ = state.Clicks(MouseLeft)
		feed.PointerLeaves()
	})
	if allocations != 0 {
		test.Errorf("feeding and reading the mouse allocated %v times a step", allocations)
	}
}
