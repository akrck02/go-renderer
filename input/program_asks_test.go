package input

import (
	"testing"
	"time"
)

func TestFrameRequestsKeepTheEarliest(test *testing.T) {
	state := NewState()
	now := time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC)
	state.Now = func() time.Time { return now }
	if _, wanted := state.Feed().TakeFrameRequest(); wanted {
		test.Fatal("no request made")
	}
	state.RequestFrame(500 * time.Millisecond)
	state.RequestFrame(200 * time.Millisecond)
	state.RequestFrame(time.Second)
	now = now.Add(50 * time.Millisecond)
	if delay, wanted := state.Feed().TakeFrameRequest(); !wanted || delay != 150*time.Millisecond {
		test.Fatalf("got %v, %v", delay, wanted)
	}
	if _, wanted := state.Feed().TakeFrameRequest(); wanted {
		test.Fatal("a request is taken once")
	}
}

// The backend tells a wait from an animation's next frame by the delay the program asked for,
// which time passing does not shorten: a caret's blink asked 500 ms ahead is a 500 ms wait even
// read 50 ms later, when 450 ms are left. It is the delay of the earliest request, it leaves the
// request for TakeFrameRequest, and it is gone with it.
func TestTheDelayAskedForIsKeptAsAskedUntilTheRequestIsTaken(test *testing.T) {
	state := NewState()
	now := time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC)
	state.Now = func() time.Time { return now }
	if _, asked := state.Feed().AskedFrameDelay(); asked {
		test.Fatal("no request made, but a delay was asked")
	}
	state.RequestFrame(time.Second)
	state.RequestFrame(500 * time.Millisecond)
	now = now.Add(50 * time.Millisecond)
	state.RequestFrame(900 * time.Millisecond) // later than the 500 ms one: not the earliest
	if delay, asked := state.Feed().AskedFrameDelay(); !asked || delay != 500*time.Millisecond {
		test.Fatalf("the delay asked reads %v, %v; want 500ms", delay, asked)
	}
	if delay, wanted := state.Feed().TakeFrameRequest(); !wanted || delay != 450*time.Millisecond {
		test.Fatalf("the request taken is %v, %v; want the 450ms left", delay, wanted)
	}
	if _, asked := state.Feed().AskedFrameDelay(); asked {
		test.Error("a delay is still asked after its request was taken")
	}
}
