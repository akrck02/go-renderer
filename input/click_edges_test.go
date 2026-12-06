package input

import "testing"

// Hunter q, round 84: clicks at the edges of Clicked's rule.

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
// pointer, clicked to give it the focus; windowloop never asks GLFW where the pointer is) is still a
// click when the first position, reported while the button is held, is where it was pressed.
// Clicked measures from the cursor's zero place instead, so that report reads as a drag.
func TestAPressBeforeAnyPositionIsMeasuredFromTheFirstOne(test *testing.T) {
	test.Skip("hunter: SetButton records heldFrom from CursorX, CursorY even before any position is known (0, 0), so the first MoveCursor while held marks the button wandered and a still click is no click (severity 2, pre-existing in ef01f59; device path unproven)")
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

// A finger is no click once it rolls past 4 layout pixels, but a phone itself counts a touch as a
// tap until it moves past its touch slop (Android's ViewConfiguration: 8 dp, the layout pixels the
// TouchPointer is given), so taps a phone would take are lost.
func TestATapThatRollsLessThanAPhonesTouchSlopIsAClick(test *testing.T) {
	test.Skip("hunter: TouchPointer uses ClickDistancePixels (4) for fingers; a tap that rolls 6 layout pixels, inside Android's 8 dp touch slop, is no click (severity 2, pre-existing in ef01f59)")
	const androidTouchSlop = 8.0
	state := NewState()
	var pointer TouchPointer
	pointer.Begin(state, 1, 100, 100, 1)
	state.Feed().EndFrame()
	pointer.End(state, 1, 100+androidTouchSlop*0.75, 100, 1)
	if !state.Clicked(MouseLeft) {
		test.Error("a tap that rolled 6 layout pixels is no click")
	}
}
