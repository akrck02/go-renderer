package collectortest

import (
	"runtime"
	"sync/atomic"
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
	Settle(test)
	select {
	case <-ran:
	default:
		test.Error("an earlier object's cleanup had not run when Settle returned")
	}
}

// failingTest records a failure in place of the test it stands for, and ends the goroutine as
// testing.T's Fatalf does.
type failingTest struct {
	testing.TB
	failed bool
}

func (test *failingTest) Helper() {}

func (test *failingTest) Fatalf(string, ...any) {
	test.failed = true
	runtime.Goexit()
}

// When cleanups queued before a test are still running at the deadline, Settle fails the test
// instead of returning as if they had run: the test would count their leftovers.
func TestSettleFailsTheTestWhenItsDeadlinePasses(test *testing.T) {
	const shortDeadline = 50 * time.Millisecond
	release := make(chan struct{})
	object := new([16]byte)
	runtime.AddCleanup(object, func(release chan struct{}) { <-release }, release)
	runtime.KeepAlive(object)
	object = nil
	recorder := &failingTest{TB: test}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		settleWithin(recorder, shortDeadline)
	}()
	<-ended
	close(release) // let the cleanup end, so later tests settle
	if !recorder.failed {
		test.Error("Settle returned without failing while a cleanup queued before it still ran")
	}
}

// earlierCleanups and earlierCleanupTime stand for an earlier test's leftovers: a few cleanups
// that take a while, as deleting a large batch of GPU objects does.
const earlierCleanups, earlierCleanupTime = 4, 200 * time.Millisecond

// Cleanups queued before Settle have all finished when it returns, slow ones too.
func TestSettleWaitsForSlowCleanupsQueuedBeforeIt(test *testing.T) {
	var finished atomic.Int32
	for range earlierCleanups {
		object := new([16]byte)
		runtime.AddCleanup(object, func(int) { time.Sleep(earlierCleanupTime); finished.Add(1) }, 0)
		runtime.KeepAlive(object)
	}
	runtime.GC() // the earlier test's objects are collected and their cleanups queued
	Settle(test)
	if done := finished.Load(); done != earlierCleanups {
		test.Errorf("Settle returned with %d of the %d cleanups queued before it finished", done, earlierCleanups)
	}
	time.Sleep(earlierCleanups * earlierCleanupTime) // let them end before the next test
}
