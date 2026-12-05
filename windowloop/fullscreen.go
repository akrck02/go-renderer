package windowloop

import (
	"time"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

// Fullscreen puts a window on the whole screen when the application asks (input.State's
// SetFullscreen), and back in its place and at its size when it asks no more.
type Fullscreen struct {
	on bool
	// where the window was before it went on the whole screen, in screen coordinates
	x, y, width, height int
	settlesBy           time.Time // when the window should have its new size
}

// How long a window may take to get its new size, and how often it is drawn meanwhile.
const (
	settleTime  = 500 * time.Millisecond
	settleFrame = 16 * time.Millisecond
)

// Apply follows the application's request, when it changed.
func (fullscreen *Fullscreen) Apply(window *glfw.Window, state *input.State) {
	wanted := state.Fullscreen()
	if wanted == fullscreen.on {
		return
	}
	fullscreen.on, fullscreen.settlesBy = wanted, time.Now().Add(settleTime)
	if !wanted {
		// the bar first: shown after the size, libdecor takes its height from the content
		decorate(window, true)
		window.SetMonitor(nil, fullscreen.x, fullscreen.y, fullscreen.width, fullscreen.height, glfw.DontCare)
		return
	}
	fullscreen.x, fullscreen.y = window.GetPos()
	fullscreen.width, fullscreen.height = window.GetSize()
	monitor := monitorUnder(window)
	if monitor == nil {
		fullscreen.on = false // no screen to fill (a headless display): it stays a window
		state.SetFullscreen(false)
		return
	}
	decorate(window, false)
	mode := monitor.GetVideoMode()
	window.SetMonitor(monitor, 0, 0, mode.Width, mode.Height, mode.RefreshRate)
}

// KeepDrawing asks for frames while the window settles into its new size: Wayland does not
// always send a size event, and a window that draws on demand would sleep on the old one.
func (fullscreen *Fullscreen) KeepDrawing(state *input.State, now time.Time) {
	if fullscreen.settling(now) {
		state.RequestFrame(settleFrame)
	}
}

func (fullscreen *Fullscreen) settling(now time.Time) bool {
	return now.Before(fullscreen.settlesBy)
}

// monitorUnder is the screen that holds most of a window, or the main one; nil without screens.
func monitorUnder(window *glfw.Window) *glfw.Monitor {
	x, y := window.GetPos()
	width, height := window.GetSize()
	var best *glfw.Monitor
	bestShared := 0
	for _, monitor := range glfw.GetMonitors() {
		left, top := monitor.GetPos()
		mode := monitor.GetVideoMode()
		if mode == nil {
			continue
		}
		shared := overlap(x, x+width, left, left+mode.Width) * overlap(y, y+height, top, top+mode.Height)
		if best == nil || shared > bestShared {
			best, bestShared = monitor, shared
		}
	}
	return best
}

// overlap is how long two spans on a line share.
func overlap(start, end, otherStart, otherEnd int) int {
	return max(0, min(end, otherEnd)-max(start, otherStart))
}

// decorate shows or hides a Wayland window's title bar, drawn by libdecor. On the whole screen it
// must be hidden: libdecor keeps the bar's room above the content even when it draws no bar, so
// the frame starts a bar's height down and a black band shows over it. Elsewhere the system takes
// the bar away by itself.
func decorate(window *glfw.Window, shown bool) {
	if glfw.GetPlatform() != glfw.PlatformWayland {
		return
	}
	value := glfw.False
	if shown {
		value = glfw.True
	}
	window.SetAttrib(glfw.Decorated, value)
}
