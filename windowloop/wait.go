package windowloop

import (
	"runtime/debug"
	"time"

	"github.com/akrck02/go-renderer/frameloop"
	"github.com/akrck02/go-renderer/input"
	"github.com/go-gl/glfw/v3.4/glfw"
)

// waitForEvents polls the window's events, or, drawing on demand, sleeps until there is work. It
// tells whether a frame may be due: false only when it woke just to look at a game pad.
func (running *loop) waitForEvents() (woken bool) {
	if running.onDemand {
		state := running.app.Input
		running.followUp, woken = waitForWork(idleWaiter{state: state}, state, running.followUp, running.pad.present)
		return woken
	}
	glfw.PollEvents()
	return true
}

// padLookInterval is how often a window that draws on demand looks at a connected game pad while
// nothing else wakes it: GLFW raises no event for a pad, so it is read on a clock, about once a
// frame of a 60 Hz screen.
const padLookInterval = time.Second / 60

// waitForWork sleeps until a frame is needed, for applications that draw on demand: until input
// arrives, until the time of a frame asked for with RequestFrame, or until Wake. While a game pad
// is connected, it sleeps at most padLookInterval, so the loop can read the pad; such a wake is
// not work by itself (woken false) unless something else came. A frame that had input is
// followed by one more, so what depends on where things were laid out (the look of the control
// under the pointer) catches up with a layout that just changed. It returns whether the next
// frame is such a follow-up.
func waitForWork(window waiter, state *input.State, followUp, padPresent bool) (nextFollowUp, woken bool) {
	delay, wanted := state.Feed().TakeFrameRequest()
	woken = true
	switch {
	case followUp || wanted && delay == 0:
		window.poll()
	case wanted && (!padPresent || delay <= padLookInterval):
		// asked for again while waiting: input or Wake may end the wait before its time, and the
		// frame asked for must still come then; a wait that ran its course spends it
		state.RequestFrame(delay)
		if window.waitAtMost(delay) {
			state.Feed().TakeFrameRequest()
		}
	case padPresent:
		if wanted {
			state.RequestFrame(delay) // kept for its time, after this look at the pad
		}
		woken = !window.waitAtMost(padLookInterval)
	default:
		sleepReleasingMemory(window)
	}
	hadInput := window.hadInput()
	return frameloop.FollowedAtOnce(true, hadInput), woken || hadInput // waitForWork runs only on demand
}

// idleBeforeRelease is how long a window that draws on demand waits with nothing to do before
// it gives the system back the memory the program no longer uses.
const idleBeforeRelease = 3 * time.Second

// waiter is what waiting for work needs from the window: the real one waits for GLFW's events, a
// test's pretends to.
type waiter interface {
	poll()                                 // reads the events waiting, without waiting
	waitAtMost(time.Duration) (slept bool) // slept: nothing woke it before the time was up
	waitForever()
	hadInput() bool
	release()
}

// sleepReleasingMemory sleeps until there is work. A program's memory holds what it no longer
// uses until the collector runs, and the runtime gives freed pages back to the system only
// slowly, so an idle window would keep the memory of its busiest moment. Once the window has had
// nothing to do for idleBeforeRelease, it collects and gives that memory back, then sleeps on:
// once per idle spell, while nobody is waiting for a frame.
func sleepReleasingMemory(window waiter) {
	slept := window.waitAtMost(idleBeforeRelease)
	if !slept || window.hadInput() {
		return // woken by input or Wake: there is a frame to draw
	}
	window.release()
	window.waitForever()
}

// idleWaiter waits for a GLFW window's events and gives memory back through the runtime.
type idleWaiter struct{ state *input.State }

func (idleWaiter) poll() { glfw.PollEvents() }

func (idleWaiter) waitAtMost(duration time.Duration) bool {
	started := time.Now()
	glfw.WaitEventsTimeout(duration.Seconds())
	return time.Since(started) >= duration
}

func (idleWaiter) waitForever()          { glfw.WaitEvents() }
func (waiter idleWaiter) hadInput() bool { return waiter.state.Feed().HasInput() }
func (idleWaiter) release()              { debug.FreeOSMemory() }
