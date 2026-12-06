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
	"sync/atomic"
	"time"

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

var (
	insets     atomic.Pointer[Insets]
	systemDark atomic.Bool
	graphics   atomic.Pointer[string]
	wanted     atomic.Bool // a frame was asked for from another goroutine (Wake)
)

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
