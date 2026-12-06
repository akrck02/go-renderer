//go:build !darwin

package windowloop

// OnMainThread tells whether the calling thread is the process's main thread, the only one macOS
// delivers window events on. Other systems ask for no thread of their own, so there it is always
// true.
func OnMainThread() bool { return true }
