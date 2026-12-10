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
// read 50 ms later, when 450 ms are left. It is the shortest delay asked, it leaves the request
// for TakeFrameRequest, and it is gone with it.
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
	state.RequestFrame(900 * time.Millisecond) // longer: not the delay asked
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

// Update asks for a caret's blink 101 ms ahead, and Draw, 3 ms later, for an animation's next
// frame 99 ms ahead. The blink falls due first, and the loop sleeps until then; but the program
// is animating, and the delay asked says so: it is the shortest asked, whichever comes due first.
func TestTheDelayAskedIsTheShortestEvenWhenALongerOneFallsDueFirst(test *testing.T) {
	state := NewState()
	now := time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC)
	state.Now = func() time.Time { return now }
	state.RequestFrame(101 * time.Millisecond)
	now = now.Add(3 * time.Millisecond)
	state.RequestFrame(99 * time.Millisecond)
	if delay, _ := state.Feed().AskedFrameDelay(); delay != 99*time.Millisecond {
		test.Errorf("the delay asked is %v, want the animation's 99ms", delay)
	}
	if left, _ := state.Feed().TakeFrameRequest(); left != 98*time.Millisecond {
		test.Errorf("the frame is due in %v, want the blink's 98ms", left)
	}
}

// A loop that sleeps until the frame asked for may be woken sooner (input, Wake): it looks at the
// time left without taking the request, so the request stays as the program asked it.
func TestLookingAtTheTimeLeftLeavesTheRequestAsAsked(test *testing.T) {
	state := NewState()
	now := time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC)
	state.Now = func() time.Time { return now }
	state.RequestFrame(101 * time.Millisecond)
	now = now.Add(2 * time.Millisecond)
	if left, wanted := state.Feed().FrameDueIn(); !wanted || left != 99*time.Millisecond {
		test.Fatalf("the frame is due in %v (%v), want 99ms", left, wanted)
	}
	if delay, wanted := state.Feed().AskedFrameDelay(); !wanted || delay != 101*time.Millisecond {
		test.Errorf("after a look, the delay asked is %v (%v), want 101ms", delay, wanted)
	}
}
