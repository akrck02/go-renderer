// Package crashreport keeps what an Android program's last crash left, in plain Go so its rules
// are tested on any computer: the Go runtime writes a crash's report to a file in the
// application's folder, and the next run takes it from there (android.LastCrash).
package crashreport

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

// Reports keeps the report of the last run's crash. Reading it before Run empties the file for
// this run lets LastCrash answer from main's first line as well as from a frame. The answer is
// kept with the folder it was read from: one asked before goStartMain names the application's
// folder (from a package's init) came from another, and is read again from the right one. Once
// Run has read the application's folder, the answer is kept whatever the folder says later.
type Reports struct {
	folder   func() string // the application's own folder, known only once the activity has said it
	mutex    sync.Mutex
	readFrom string // the folder last read from, "" before any read
	last     string
	kept     bool // Run has read the application's folder: the answer stands, wherever TMPDIR goes
}

// New keeps the crash reports of the folder that folder names when asked: the application's own,
// known only once the activity has said it.
func New(folder func() string) *Reports { return &Reports{folder: folder} }

// LastReport is what the last run's crash left, or "" when it ended well. Reading it takes it from
// its file, so the report is handed out once: the next run gets it only if this one crashes too.
func (reports *Reports) LastReport() string {
	reports.mutex.Lock()
	defer reports.mutex.Unlock()
	folder := reports.folder()
	if reports.kept || folder == reports.readFrom {
		return reports.last
	}
	reports.readFrom, reports.last = folder, ""
	path := filepath.Join(folder, crashFileName)
	previous, err := os.ReadFile(path)
	if err != nil {
		return "" // no file: no run has crashed, or none has run
	}
	reports.last = strings.TrimSpace(string(previous))
	// taken from its file, the report is handed to this run only, even one that ends before Run;
	// a file that cannot be removed leaves the report to the next run too, no worse than before
	_ = os.Remove(path)
	return reports.last
}

// Keep reads the last report, then makes the Go runtime write this run's crash, if any, to the
// file in its place (with the failing goroutine's stack: a shared library starts with no
// traceback). A phone shows a person nothing when an application closes.
func (reports *Reports) Keep() {
	reports.LastReport()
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
