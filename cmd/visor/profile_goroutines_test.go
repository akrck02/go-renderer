package main

import (
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

// Hunter q, round 93: the profile's signal goroutine, once the session is over.

// profileSettleWait is how long the profile's goroutines are given to end after it stops.
const profileSettleWait = 2 * time.Second

// TestAStoppedProfileLeavesNoGoroutineWaitingForASignal starts and stops the profile a few times,
// stopping it from two goroutines at once, as the end of a session and a Ctrl-C can: each stop
// must end the goroutine that waits for the signal, and stopping twice must not fail. The count
// is taken after a first profile, because the first signal.Notify starts os/signal's own
// goroutine, which stays for the life of the process.
func TestAStoppedProfileLeavesNoGoroutineWaitingForASignal(test *testing.T) {
	startAndStopProfile(test)
	time.Sleep(profileSettleWait / 10) // the first profile's goroutines end
	before := runtime.NumGoroutine()
	for range 3 {
		startAndStopProfile(test)
	}
	if after := settledGoroutineCount(before); after > before {
		test.Errorf("%d goroutines ran before the profiles and %d after they stopped", before, after)
	}
}

// startAndStopProfile starts a profile and stops it from two goroutines at once.
func startAndStopProfile(test *testing.T) {
	stop, err := startProfile(filepath.Join(test.TempDir(), "cpu.prof"))
	if err != nil {
		test.Fatal(err)
	}
	var stopping sync.WaitGroup
	stopping.Go(stop)
	stopping.Go(stop)
	stopping.Wait()
}

// settledGoroutineCount is how many goroutines run once those ending have had time to drop to
// wanted.
func settledGoroutineCount(wanted int) int {
	deadline := time.Now().Add(profileSettleWait)
	for runtime.NumGoroutine() > wanted && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	return runtime.NumGoroutine()
}
