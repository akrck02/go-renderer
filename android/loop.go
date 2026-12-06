//go:build android

package android

/*
#include <stdlib.h>
#include "activity.h"
*/
import "C"

import (
	"math"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/akrck02/go-renderer/android/internal/crashreport"
	"github.com/akrck02/go-renderer/android/internal/framepacing"
	"github.com/akrck02/go-renderer/frameloop"
	"github.com/akrck02/go-renderer/gles"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
)

// Options tune the window.
type Options struct {
	// MaxFramesPerSecond caps how often it draws; 0 = 60. Phones refresh at 90 or 120 Hz, and a
	// finger dragging a 3D view would otherwise ask for a frame at every touch event.
	MaxFramesPerSecond int
	// Hidden is called on the drawing goroutine when the program leaves the screen (another
	// application comes up, the phone locks): Android may end it after that without a word, so it
	// is the moment to keep what must survive.
	Hidden func()
	// Shown is called on the drawing goroutine when the program comes on the screen: at its start,
	// and back from another application or the lock screen. It is the moment to play again what
	// Hidden stopped (a sound).
	Shown func()
}

// Insets are what the system's bars cover of each edge, in layout pixels.
type Insets struct{ Top, Bottom, Left, Right float32 }

var (
	insets     atomic.Pointer[Insets]
	systemDark atomic.Bool
	graphics   atomic.Pointer[string]
	wanted     atomic.Bool // a frame was asked for from another goroutine (Wake)
)

// CurrentInsets returns what the system's bars cover, as last read.
func CurrentInsets() Insets {
	if read := insets.Load(); read != nil {
		return *read
	}
	return Insets{}
}

// SystemPrefersDark tells whether the phone is in its dark theme, as last read.
func SystemPrefersDark() bool { return systemDark.Load() }

// Graphics names the phone's OpenGL ES and GPU once the window has drawn, or what stopped it.
func Graphics() string {
	if text := graphics.Load(); text != nil {
		return *text
	}
	return ""
}

// crashes are the program's, in os.TempDir, which goStartMain sets to the application's folder.
var crashes = crashreport.New(os.TempDir)

// LastCrash is the report of the last run's crash, or "" when it ended well. It can be asked from
// main's first line, before Run.
func LastCrash() string { return crashes.LastReport() }

// Wake makes the window draw a frame now: for a program whose data changes on another goroutine.
// Safe from any goroutine.
func Wake() {
	wanted.Store(true)
	wake()
}

// activityWindow is the drawing thread's state.
type activityWindow struct {
	activityThread
	app      *window.Application
	draw     func(functions GL, fresh bool) error
	clock    *frameloop.Clock
	reader   queueReader
	surface  C.surface
	open     bool                      // the surface is there to draw on
	fresh    bool                      // the graphics context is new: the renderers are made again
	limit    framepacing.FrameCap      // at most MaxFramesPerSecond
	next     framepacing.FrameSchedule // when the next frame is due
	insetsOK bool                      // the window's own insets were read, not the bars' standard heights
}

// Run draws the application in the activity's window until the program ends (Android ends it).
// draw paints one frame with gl; fresh says the graphics context is new (the first frame, or the
// first after coming back from the background), when renderers must be made again. When the
// application sets Stop, or its Update returns an error, the activity is finished and Run returns
// that error; when draw fails, the window stays and Graphics says why. It must be called from main.
func Run(app *window.Application, options Options, draw func(functions GL, fresh bool) error) error {
	crashes.Keep()
	if app.Input == nil {
		app.Input = input.NewState()
	}
	rate := options.MaxFramesPerSecond
	if rate <= 0 {
		rate = defaultFramesPerSecond
	}
	if app.Input.Clipboard == nil {
		app.Input.Clipboard = systemClipboard{}
	}
	current := &activityWindow{
		app:            app,
		draw:           draw,
		clock:          frameloop.NewClock(app.FixedStepSeconds),
		limit:          framepacing.FrameCap{Interval: time.Second / time.Duration(rate)},
		next:           framepacing.FrameSchedule{Asked: true},
		activityThread: activityThread{hidden: options.Hidden, shown: options.Shown},
	}
	current.reader.state = app.Input
	drawing = current
	done := make(chan error, 1)
	go func() { done <- current.run() }()
	return <-done
}

// defaultFramesPerSecond is the cap when Options.MaxFramesPerSecond gives none: most phones' screens
// refresh 60 times a second.
const defaultFramesPerSecond = 60

// drawing is the window being run: the program's steps, which run on its thread, reach it.
var drawing *activityWindow

// run is the drawing thread: it waits on its looper for touches and news, and draws.
func (current *activityWindow) run() error {
	runtime.LockOSThread() // the graphics context and the looper belong to this thread
	prepareLooper()
	defer current.end()
	current.javaEnvironment = C.attach_thread()
	current.reader.javaEnvironment = current.javaEnvironment
	current.readSystem()
	for !current.app.Stop {
		C.ALooper_pollOnce(current.timeout(), nil, nil, nil)
		takeNews(current.act)
		if current.reader.readQueue(current.queue) {
			current.next.Asked = true
		}
		if wanted.Swap(false) {
			current.next.Asked = true
		}
		current.next.Arrive(time.Now())
		if err := current.paintWhenDue(); err != nil {
			return err
		}
	}
	return nil
}

// end lets go of the surface, then ends as any drawing thread: when the program stops or a step
// fails, the activity finishes instead of hanging on its next window or input queue taken away.
func (current *activityWindow) end() {
	current.closeSurface()
	current.activityThread.end()
}

// timeout is how long the looper may sleep, in milliseconds: -1 until something happens.
func (current *activityWindow) timeout() C.int {
	if !current.open {
		return -1
	}
	wait, due := current.next.Wait(time.Now(), &current.limit)
	if !due {
		return -1
	}
	return milliseconds(wait)
}

func milliseconds(wait time.Duration) C.int {
	if wait <= 0 {
		return 0
	}
	return C.int(math.Ceil(float64(wait) / float64(time.Millisecond)))
}

// act acts on what the activity said: the window is its own, the rest is followed as on any thread.
func (current *activityWindow) act(news event) {
	switch news.kind {
	case windowCreated:
		current.openSurface(news.window)
	case windowDestroyed:
		current.closeSurface()
	case activityChanged:
		if news.change == changeConfiguration || news.change == changeResumed {
			current.readSystem() // the theme, the density or the bars may have changed, before Shown
		}
		if news.change == changePaused {
			current.reader.letGo()
		}
		current.follow(news)
		if news.change == changeContent {
			current.insetsOK = false // the keyboard came or went: what covers the window's bottom changed
		}
		current.next.Asked = true
	default:
		current.follow(news)
	}
}

func (current *activityWindow) openSurface(native *C.ANativeWindow) {
	if C.surface_open(native, &current.surface) == 0 {
		failure := "could not make an OpenGL ES context for the window"
		graphics.Store(&failure)
		logError(failure)
		return
	}
	current.open, current.fresh, current.next.Asked, current.insetsOK = true, true, true, false
	current.showPlainBackground()
}

// showPlainBackground shows the theme's plain white or black at once: the program's first frame
// may take a moment (the Go runtime starting, fonts read), and Android takes its starting screen
// away as soon as the window is there, which would otherwise be black until then.
func (current *activityWindow) showPlainBackground() {
	shade := float32(1)
	if systemDark.Load() {
		shade = 0
	}
	GL{}.SetClearColor(shade, shade, shade, 1)
	GL{}.Clear(gles.ColorBufferBit)
	// not present(): a context lost here, just made, would be made again in a loop; the first
	// frame's present notices it instead
	C.surface_present(&current.surface)
}

func (current *activityWindow) closeSurface() {
	if !current.open {
		return
	}
	C.surface_close(&current.surface)
	current.open = false
}

// readSystem reads the screen's density, the phone's theme and the colours of its wallpaper.
func (current *activityWindow) readSystem() {
	density := float32(C.screen_density())
	current.reader.scale = 1
	if density > 0 {
		current.reader.scale = density / baselineDensity
	}
	if current.javaEnvironment != nil {
		systemDark.Store(C.night_mode(current.javaEnvironment) != 0)
		textScale.Store(float32(C.font_scale(current.javaEnvironment)))
		readPalettes(current.javaEnvironment)
		displayQuarterTurns.Store(int32(C.display_quarter_turns(current.javaEnvironment)))
	}
	current.insetsOK = false
}

// baselineDensity is the screen density, in dots per inch, at which a layout pixel is a screen
// pixel: layout pixels are Android's dp, 1/160 inch (DisplayMetrics.DENSITY_DEFAULT).
const baselineDensity = 160

// readInsets reads what the system's bars cover until the window's own insets are known; before the
// window is shown Android only knows the bars' standard heights.
func (current *activityWindow) readInsets() {
	// while typing, the on-screen keyboard comes and goes over the bottom of the window
	if (current.insetsOK && !keyboardShown) || current.javaEnvironment == nil {
		return
	}
	var top, bottom, left, right C.int
	scale := current.reader.scale
	if C.window_insets(current.javaEnvironment, &top, &bottom, &left, &right) != 0 {
		current.insetsOK = true
	} else {
		top, bottom = C.int(barHeight(current.javaEnvironment, "status_bar_height")), C.int(barHeight(current.javaEnvironment, "navigation_bar_height"))
	}
	insets.Store(&Insets{Top: float32(top) / scale, Bottom: float32(bottom) / scale, Left: float32(left) / scale, Right: float32(right) / scale})
}

func barHeight(javaEnvironment *C.JNIEnv, name string) int {
	text := C.CString(name)
	defer C.free(unsafe.Pointer(text))
	return int(C.bar_height(javaEnvironment, text))
}

// paintWhenDue runs the frame's update steps and draws, when a frame is wanted and the cap allows
// one.
func (current *activityWindow) paintWhenDue() error {
	if !current.open || !current.next.Asked || !current.limit.Begin(time.Now()) {
		return nil
	}
	current.next.Asked = false
	current.readInsets()
	state := current.app.Input
	width, height := state.FramebufferWidth, state.FramebufferHeight
	current.updateSizes()
	resized := state.FramebufferWidth != width || state.FramebufferHeight != height
	hadInput := state.Feed().HasInput()
	stepped, err := frameloop.StepFrame(current.clock, current.app, resized)
	if err != nil {
		return err
	}
	if state.Feed().BackUnanswered() {
		C.leave_program() // nothing in the program went back: it leaves, as phones' own do
	}
	behind := C.surface_behind(&current.surface) != 0
	if frameloop.PaintWanted(current.app, current.fresh, behind, stepped) {
		current.paint()
		frameloop.NoteFrameRequest(current.clock, current.app) // a frame asked for from Draw
	}
	// one drawn at the size before a rotation is drawn again, now the surface has the new one
	current.next.Asked = frameloop.FollowedAtOnce(current.app.DrawOnDemand, hadInput) || behind
	if delay, requested := state.Feed().TakeFrameRequest(); requested {
		current.next.RequestAt(time.Now().Add(delay))
	}
	return nil
}

// paint draws a frame and shows it. A draw that fails leaves the window empty, and Graphics says
// why.
func (current *activityWindow) paint() {
	if current.fresh && Graphics() == "" {
		text := description() + " · ES " + string(rune('0'+current.surface.version))
		graphics.Store(&text)
	}
	if err := current.draw(GL{}, current.fresh); err != nil {
		failure := "could not draw: " + err.Error()
		graphics.Store(&failure)
		return
	}
	current.fresh = false
	current.present()
}

// contextLost is what surface_present answers when the GPU lost the graphics context, and
// frameShown when the frame reached the screen.
const (
	contextLost = -1
	frameShown  = 1
)

// firstFrame logs once, to Android's log, when the program's first frame reaches the screen: with
// the lines written when the library loads and main starts, logcat's timestamps tell how long a
// start takes, which Android's own "Displayed" line does not (it counts the window's first,
// empty frame).
var firstFrame sync.Once

// present shows the frame drawn. A context the GPU lost leaves the window black for as long as the
// window stays, so the surface is made again: the next frame is fresh, and the renderers are made
// again, as after a return from the background.
func (current *activityWindow) present() {
	result := C.surface_present(&current.surface)
	if result == frameShown {
		firstFrame.Do(func() { logInformation("the first frame is shown") })
		return
	}
	if result != contextLost {
		return // a swap that failed otherwise has no remedy here: the next frame swaps again
	}
	logError("the graphics context was lost: making it again")
	window := current.surface.window // surface_close forgets it
	current.closeSurface()
	current.openSurface(window)
}

// updateSizes tells the input state the framebuffer's size in pixels and the window's in layout
// pixels.
func (current *activityWindow) updateSizes() {
	var width, height C.int
	C.surface_size(&current.surface, &width, &height)
	state, scale := current.app.Input, current.reader.scale
	state.FramebufferWidth, state.FramebufferHeight = int(width), int(height)
	state.WindowWidth, state.WindowHeight = int(float32(width)/scale), int(float32(height)/scale)
}
