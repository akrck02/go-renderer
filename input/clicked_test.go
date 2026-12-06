package input

import (
	"testing"
	"time"
)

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

// How far a press may wander and still click depends on what pressed, not on the screen: a finger
// wobbles more than a mouse (Android allows it 8 dp, iOS 10 points; Windows a mouse 4 pixels), and
// a TouchPointer already turns screen pixels into layout pixels, the same size on any screen.
func TestAFingerMayWanderFartherThanAMouseOnAnyScreen(test *testing.T) {
	for _, example := range []struct {
		name          string
		scale         float32 // screen pixels per layout pixel
		wanderScreen  float32 // how far the finger moves, in screen pixels
		fingerClicked bool
	}{
		{"6 layout pixels on a plain screen", 1, 6, true},
		{"6 layout pixels on a dense phone", 3, 18, true},
		{"10 layout pixels on a dense phone", 3, 30, false},
	} {
		state := NewState()
		var pointer TouchPointer
		pointer.Begin(state, 1, 300, 300, example.scale)
		state.Feed().EndFrame()
		pointer.Move(state, 1, 300+example.wanderScreen, 300, example.scale)
		state.Feed().EndFrame()
		pointer.End(state, 1, 300+example.wanderScreen, 300, example.scale)
		if state.Clicked(MouseLeft) != example.fingerClicked {
			test.Errorf("a finger, %s: clicked %v, want %v", example.name, state.Clicked(MouseLeft), example.fingerClicked)
		}
	}
	state := NewState()
	feed := state.Feed()
	feed.MoveCursor(100, 100)
	feed.SetButton(MouseLeft, true)
	feed.MoveCursor(106, 100)
	feed.SetButton(MouseLeft, false)
	if state.Clicked(MouseLeft) {
		test.Error("a mouse that wandered 6 pixels clicked; a finger may, a mouse may not")
	}
}

// Two quick taps are a double tap even when the second lands a little off the first: a finger
// cannot hit the same pixel twice (Chromium allows 20 DIP between them, Android 100 dp). A mouse
// keeps its tighter 4 pixels.
func TestTwoQuickTapsAFewPixelsApartAreADoubleTap(test *testing.T) {
	now := time.Unix(0, 0)
	state := NewState()
	state.Now = func() time.Time { return now }
	var pointer TouchPointer
	pointer.Begin(state, 1, 300, 300, 3)
	pointer.End(state, 1, 300, 300, 3)
	state.Feed().EndFrame()
	now = now.Add(150 * time.Millisecond)
	pointer.Begin(state, 2, 330, 315, 3) // 10 and 5 layout pixels off
	if clicks := state.Clicks(MouseLeft); clicks != 2 {
		test.Errorf("a second tap 10 layout pixels off, 0.15 s later, is click %d, want 2", clicks)
	}
	state.Feed().EndFrame()
	feed := state.Feed()
	feed.SetButton(MouseLeft, false)
	feed.MoveCursor(500, 500)
	feed.SetButton(MouseLeft, true)
	feed.SetButton(MouseLeft, false)
	feed.EndFrame()
	now = now.Add(150 * time.Millisecond)
	feed.MoveCursor(510, 505)
	feed.SetButton(MouseLeft, true)
	if clicks := state.Clicks(MouseLeft); clicks != 1 {
		test.Errorf("a mouse's second press 10 pixels off is click %d, want 1", clicks)
	}
}
