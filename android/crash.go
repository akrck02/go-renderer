package android

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
)

// crashFileName is the file in the application's own folder that the Go runtime writes a crash's
// report to.
const crashFileName = "last-crash.txt"

// crashReports keeps the report of the last run's crash. Reading it before Run empties the file for
// this run lets LastCrash answer from main's first line as well as from a frame. The answer is
// kept with the folder it was read from: one asked before goStartMain names the application's
// folder (from a package's init) came from another, and is read again from the right one. Once
// Run has read the application's folder, the answer is kept whatever the folder says later.
type crashReports struct {
	folder   func() string // the application's own folder, known only once the activity has said it
	mutex    sync.Mutex
	readFrom string // the folder last read from, "" before any read
	last     string
	kept     bool // Run has read the application's folder: the answer stands, wherever TMPDIR goes
}

// crashes are the program's, in os.TempDir, which goStartMain sets to the application's folder.
var crashes = &crashReports{folder: os.TempDir}

// lastReport is what the last run's crash left, or "" when it ended well.
func (reports *crashReports) lastReport() string {
	reports.mutex.Lock()
	defer reports.mutex.Unlock()
	folder := reports.folder()
	if reports.kept || folder == reports.readFrom {
		return reports.last
	}
	reports.readFrom, reports.last = folder, ""
	previous, err := os.ReadFile(filepath.Join(folder, crashFileName))
	if err != nil {
		return "" // no file: no run has crashed, or none has run
	}
	reports.last = strings.TrimSpace(string(previous))
	return reports.last
}

// keep reads the last report, then makes the Go runtime write this run's crash, if any, to the
// file in its place (with the failing goroutine's stack: a shared library starts with no
// traceback). A phone shows a person nothing when an application closes.
func (reports *crashReports) keep() {
	reports.lastReport()
	reports.mutex.Lock()
	reports.kept = true // the program may point TMPDIR elsewhere later: the report is this one
	folder := reports.readFrom
	reports.mutex.Unlock()
	_ = os.MkdirAll(folder, 0o700) // if it cannot be made, Create says so below
	// empty: a run that ends well leaves nothing
	file, err := os.Create(filepath.Join(folder, crashFileName))
	if err != nil {
		return // no report this run: the program runs on without one
	}
	debug.SetTraceback("single")
	_ = debug.SetCrashOutput(file, debug.CrashOptions{}) // fails only for a closed file
	_ = file.Close()                                     // the runtime keeps its own copy
}
