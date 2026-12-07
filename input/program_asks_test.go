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
