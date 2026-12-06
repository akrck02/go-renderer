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

// crashReports keeps the report of the last run's crash. Reading it once, before Run empties the
// file for this run, lets LastCrash answer from main's first line as well as from a frame.
type crashReports struct {
	folder func() string // the application's own folder, known only once the activity has said it
	once   sync.Once
	last   string
}

// crashes are the program's, in os.TempDir, which goStartMain sets to the application's folder.
var crashes = &crashReports{folder: os.TempDir}

// lastReport is what the last run's crash left, or "" when it ended well.
func (reports *crashReports) lastReport() string {
	reports.once.Do(func() {
		previous, err := os.ReadFile(filepath.Join(reports.folder(), crashFileName))
		if err != nil {
			return // no file: no run has crashed, or none has run
		}
		reports.last = strings.TrimSpace(string(previous))
	})
	return reports.last
}

// keep reads the last report, then makes the Go runtime write this run's crash, if any, to the
// file in its place (with the failing goroutine's stack: a shared library starts with no
// traceback). A phone shows a person nothing when an application closes.
func (reports *crashReports) keep() {
	reports.lastReport()
	folder := reports.folder()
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
