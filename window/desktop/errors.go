package desktop

import "github.com/akrck02/go-renderer/failure"

// The code keeps the prefix of the package's old name, windowloop: a code is a stable name that
// programs check and people search for, and moving the package to window/desktop changed no
// behaviour, so it changed no code.

// NotOnMainThread is returned by a window's Run called from another thread than the
// program's main one, where macOS delivers no window events. The fix: call runtime.LockOSThread in
// an init function of package main.
var NotOnMainThread = failure.Define("windowloop.not-on-main-thread",
	"the window loop must run on the main thread; call runtime.LockOSThread in an init function of package main")
