// Package collectortest helps tests that wait for the garbage collector: for what a program let
// go of to be collected and its cleanups (runtime.AddCleanup) to run. When they run is up to the
// runtime and to the machine's load, so a test waits for what it expects, up to a deadline long
// enough for a loaded machine, not through a fixed count of short sleeps.
package collectortest

import (
	"runtime"
	"runtime/metrics"
	"testing"
	"time"
)

// Deadline is the longest a test waits for the collector. A test that passes waits only as long
// as the cleanups take; one that fails waits this long. It is generous for a loaded machine, and
// short enough that a few dozen failing waits stay within go test's ten-minute limit.
const Deadline = 10 * time.Second

// pause is how long WaitFor lets the cleanups run between two collections.
const pause = time.Millisecond

// WaitFor runs the collector, then step (a frame that lets go of what was collected), until done
// reports true or Deadline passes, and reports whether done did.
func WaitFor(done func() bool, step func()) bool {
	for started := time.Now(); time.Since(started) < Deadline; {
		if done() {
			return true
		}
		runtime.GC()
		time.Sleep(pause)
		step()
	}
	return done()
}

// Settle runs the collector and waits until every cleanup queued so far has run, and fails the
// test when Deadline passes first. Cleanups queued by earlier tests (another run's meshes, a
// loaded collector) then neither land in the next test's counts nor eat into its wait. The
// runtime runs cleanups on several goroutines at once, so waiting for one marker's cleanup is not
// enough: Settle compares the runtime's counts of cleanups queued and executed.
func Settle(test testing.TB) {
	test.Helper()
	settleWithin(test, Deadline)
}

// settleWithin is Settle with a deadline of its own.
func settleWithin(test testing.TB, deadline time.Duration) {
	test.Helper()
	runtime.GC()
	runtime.GC() // a second cycle queues the cleanups of what the first one's freed held
	queued := cleanupCount(queuedCleanups)
	for started := time.Now(); cleanupCount(executedCleanups) < queued; {
		if time.Since(started) > deadline {
			test.Fatalf("cleanups queued before the test were still running after %v", deadline)
		}
		time.Sleep(pause)
	}
}

// The runtime's counts of the cleanups it has queued and run (runtime/metrics).
const (
	queuedCleanups   = "/gc/cleanups/queued:cleanups"
	executedCleanups = "/gc/cleanups/executed:cleanups"
)

// cleanupCount reads one of the runtime's cleanup counts.
func cleanupCount(name string) uint64 {
	sample := []metrics.Sample{{Name: name}}
	metrics.Read(sample)
	return sample[0].Value.Uint64()
}
