package collectortest

import (
	"runtime"
	"testing"
	"time"
)

// A test that waits for an object's cleanup is told it ran, and is not kept to a fixed count of
// collections: here the cleanup itself takes longer than the fifty milliseconds the GPU-release
// tests once allowed.
func TestWaitForReturnsOnceTheCleanupItWaitsForHasRun(test *testing.T) {
	const slowCleanup = 200 * time.Millisecond
	ran := make(chan struct{})
	object := new([16]byte)
	runtime.AddCleanup(object, func(ran chan struct{}) { time.Sleep(slowCleanup); close(ran) }, ran)
	runtime.KeepAlive(object)
	object = nil
	done := func() bool {
		select {
		case <-ran:
			return true
		default:
			return false
		}
	}
	steps := 0
	if !WaitFor(done, func() { steps++ }) {
		test.Fatal("WaitFor gave up before the cleanup ran")
	}
	if steps == 0 {
		test.Error("WaitFor ran no step between its collections")
	}
}

// Settle returns once the cleanups queued before it have been reached, so a test that starts
// after it does not count another test's leftovers.
func TestSettleWaitsForCleanupsQueuedBeforeIt(test *testing.T) {
	ran := make(chan struct{})
	object := new([16]byte)
	runtime.AddCleanup(object, func(ran chan struct{}) { close(ran) }, ran)
	runtime.KeepAlive(object)
	object = nil
	Settle()
	select {
	case <-ran:
	default:
		test.Error("an earlier object's cleanup had not run when Settle returned")
	}
}
