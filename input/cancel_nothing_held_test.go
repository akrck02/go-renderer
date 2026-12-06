package input

import (
	"testing"
	"time"
)

// Hunter q, round 125: Feed.CancelButton, public since c55, called when nothing is held.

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
