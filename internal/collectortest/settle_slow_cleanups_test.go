package collectortest

import (
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

// Hunter q, round 226: Settle promises that the cleanups earlier tests queued have been reached
// when it returns. It waits for one marker's cleanup only, and the runtime runs cleanups on
// several goroutines at once (since Go 1.25), so the marker's can run while earlier ones are
// still running: Settle then returns at once, and the next test counts their leftovers after all.

// earlierCleanups and earlierCleanupTime stand for an earlier test's leftovers: a few cleanups
// that take a while, as deleting a large batch of GPU objects does.
const earlierCleanups, earlierCleanupTime = 4, 200 * time.Millisecond

// Cleanups queued before Settle have all finished when it returns, slow ones too.
func TestSettleWaitsForSlowCleanupsQueuedBeforeIt(test *testing.T) {
	test.Skip("hunter: Settle waits for its marker only, and returns while earlier, slower cleanups still run (round 226)")
	var finished atomic.Int32
	for range earlierCleanups {
		object := new([16]byte)
		runtime.AddCleanup(object, func(int) { time.Sleep(earlierCleanupTime); finished.Add(1) }, 0)
		runtime.KeepAlive(object)
	}
	runtime.GC() // the earlier test's objects are collected and their cleanups queued
	Settle()
	if done := finished.Load(); done != earlierCleanups {
		test.Errorf("Settle returned with %d of the %d cleanups queued before it finished", done, earlierCleanups)
	}
	time.Sleep(earlierCleanups * earlierCleanupTime) // let them end before the next test
}
