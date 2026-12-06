// Package collectortest helps tests that wait for the garbage collector: for what a program let
// go of to be collected and its cleanups (runtime.AddCleanup) to run. When they run is up to the
// runtime and to the machine's load, so a test waits for what it expects, up to a deadline long
// enough for a loaded machine, not through a fixed count of short sleeps.
package collectortest

import (
	"runtime"
	"time"
)

// Deadline is the longest a test waits for the collector. A test that passes waits only as long
// as the cleanups take; one that fails waits this long, so it is generous.
const Deadline = 30 * time.Second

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

// Settle runs the collector and waits, up to Deadline, until a marker let go of now has had its
// cleanup run: cleanups queued by earlier tests (another run's meshes, a loaded collector) have
// then been reached, so they do not land in the next test's counts or eat into its wait.
func Settle() {
	ran := make(chan struct{})
	marker := new([16]byte)
	runtime.AddCleanup(marker, func(ran chan struct{}) { close(ran) }, ran)
	runtime.KeepAlive(marker)
	marker = nil // let go of, so the collector frees it
	deadline := time.After(Deadline)
	for {
		runtime.GC()
		select {
		case <-ran:
			return
		case <-deadline:
			return
		case <-time.After(pause):
		}
	}
}
