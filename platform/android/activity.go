//go:build android

// Package android runs go-renderer programs as Android applications, with no golang.org/x/mobile.
// Java is used only for what Android offers to Java alone (package java). The program is a shared
// library (-buildmode=c-shared) that Android's own NativeActivity loads. A little C (activity.c)
// receives the activity's callbacks and starts main. A thread of the program's own holds the
// OpenGL ES context, waits on an Android looper for touches and the activity's news, and draws
// only when something happens. Its OpenGL ES calls are direct (gl.go, gl_programs.go and
// gl_textures.go), and that matters. Going through x/mobile's bindings, which cross to another
// thread every three calls, was about two thirds of what a 3D view cost on a phone.
package android

/*
#cgo LDFLAGS: -landroid -llog -lEGL -lGLESv2
#include "activity.h"
*/
import "C"

import (
	"os"
	"sync"
	"sync/atomic"

	"github.com/akrck02/go-renderer/platform/android/callmain"
)

// eventKind is what the activity told the program.
type eventKind int

const (
	activityChanged eventKind = iota // started, resumed, paused, stopped, configuration, focus, redraw
	windowCreated
	windowDestroyed
	inputQueueCreated
	inputQueueDestroyed
)

// The activity's changes, as activity.c numbers them.
const (
	changeResumed       = 1
	changePaused        = 2
	changeConfiguration = 5
	changeRedrawNeeded  = 8
	changeContent       = 9 // what the system covers changed: the on-screen keyboard came or went
)

// event is news from the activity for the drawing thread. done, when set, is closed once the
// drawing thread has acted: Android waits for a window or an input queue to be let go before it
// takes it away.
type event struct {
	kind   eventKind
	change int
	window *C.ANativeWindow
	queue  *C.AInputQueue
	done   chan struct{}
}

var (
	events  = make(chan event, 64)
	looper  *C.ALooper // the drawing thread's, once it runs
	running atomic.Bool
	waking  sync.Mutex
)

// prepareLooper makes the drawing thread's looper. The input queue is attached with no callback,
// so the looper must accept that, and pollOnce then returns when it has events. The activity's
// news (its window, above all) may have come before there was a looper to wake: it is woken at
// once, so the first wait does not sleep on that news.
func prepareLooper() {
	waking.Lock()
	defer waking.Unlock()
	looper = C.ALooper_prepare(C.ALOOPER_PREPARE_ALLOW_NON_CALLBACKS)
	C.ALooper_wake(looper)
	running.Store(true)
}

// takeNews hands each piece of the activity's news waiting to act, then lets the activity's
// callback that waits on it return.
func takeNews(act func(news event)) {
	for {
		select {
		case news := <-events:
			act(news)
			if news.done != nil {
				close(news.done)
			}
		default:
			return
		}
	}
}

// activityThread is what every drawing thread does with the activity's news: it follows the input
// queue on its looper, calls the program when it leaves the screen and comes back, and ends.
type activityThread struct {
	javaEnvironment *C.JNIEnv // the thread's attachment to Java
	queue           *C.AInputQueue
	hidden          func() // the program's, when it leaves the screen (Options.Hidden)
	shown           func() // and when it comes back, the first time included (Options.Shown)
}

// end lets go of the input queue and of Java, finishes the activity, and keeps answering its news:
// Android's interface thread waits on it when it takes a window or a queue away, and with the
// thread gone nothing else would answer, so the interface thread would hang.
func (thread *activityThread) end() {
	if thread.queue != nil {
		C.AInputQueue_detachLooper(thread.queue)
		thread.queue = nil
	}
	if thread.javaEnvironment != nil {
		C.detach_thread() // a thread that ends attached to Java stops the whole program
	}
	waking.Lock()
	looper = nil // it goes with the thread
	waking.Unlock()
	C.finish_activity()
	go answerNewsForever()
	logInformation("the drawing thread ended")
}

// answerNewsForever lets the activity's callbacks return once nothing draws any more.
func answerNewsForever() {
	for news := range events {
		if news.done != nil {
			close(news.done)
		}
	}
}

// follow acts on the input queue's news and on pausing and resuming; other news is the thread's own.
func (thread *activityThread) follow(news event) {
	switch news.kind {
	case inputQueueCreated:
		thread.queue = news.queue
		C.AInputQueue_attachLooper(news.queue, looper, 1, nil, nil)
	case inputQueueDestroyed:
		C.AInputQueue_detachLooper(news.queue)
		thread.queue = nil
	case activityChanged:
		if news.change == changePaused && thread.hidden != nil {
			thread.hidden()
		}
		if news.change == changeResumed && thread.shown != nil {
			thread.shown()
		}
	}
}

//export goStartMain
func goStartMain(code C.uintptr_t, folder *C.char) {
	// the Go runtime read the environment when the library was loaded: what C sets now, Go does
	// not see, so the folder is set here
	if folder != nil {
		if err := os.Setenv("TMPDIR", C.GoString(folder)); err != nil {
			logError("the temporary folder could not be set: " + err.Error())
		}
	}
	sendStandardErrorToLog()
	// before main, so no text is measured before the phone's emoji can be asked
	useSystemEmoji()
	logInformation("the Go runtime runs; starting main")
	go callmain.Call(uintptr(code))
}

//export goActivityChanged
func goActivityChanged(change C.int) { send(event{kind: activityChanged, change: int(change)}) }

//export goWindowCreated
func goWindowCreated(window *C.ANativeWindow) { send(event{kind: windowCreated, window: window}) }

//export goWindowDestroyed
func goWindowDestroyed(window *C.ANativeWindow) {
	sendAndWait(event{kind: windowDestroyed, window: window})
}

//export goInputQueueCreated
func goInputQueueCreated(queue *C.AInputQueue) { send(event{kind: inputQueueCreated, queue: queue}) }

//export goInputQueueDestroyed
func goInputQueueDestroyed(queue *C.AInputQueue) {
	sendAndWait(event{kind: inputQueueDestroyed, queue: queue})
}

// send hands news to the drawing thread and wakes it.
func send(news event) {
	events <- news
	wake()
}

// sendAndWait hands news over and waits until the drawing thread has acted on it, if it runs:
// before it does, it never took what is being taken away.
func sendAndWait(news event) {
	if !running.Load() {
		return
	}
	news.done = make(chan struct{})
	send(news)
	<-news.done
}

// wake makes the drawing thread look at its news now. Safe from any thread.
func wake() {
	waking.Lock()
	defer waking.Unlock()
	if looper != nil {
		C.ALooper_wake(looper)
	}
}
