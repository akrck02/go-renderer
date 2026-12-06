package android

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"testing"
)

// Hunter q, round 114: c50 keeps the last crash with the folder it was read from, and reads again
// when os.TempDir names another folder. The folder can change more than once: before goStartMain,
// as main starts, and when a program points TMPDIR at a folder of its own for its temporary files.

// applicationWithReport is the application's folder holding a report from the last run.
func applicationWithReport(test *testing.T) (folder, report string) {
	test.Helper()
	folder, report = test.TempDir(), "panic: the drawing fell over"
	if err := os.WriteFile(filepath.Join(folder, crashFileName), []byte(report), 0o600); err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })
	return folder, report
}

// After Run, a program that points TMPDIR at a folder of its own still gets the last crash: it is
// the last run's, not the temporary folder's.
func TestTheLastCrashStaysAfterTheProgramMovesItsTemporaryFolder(test *testing.T) {
	test.Skip("hunter: LastCrash reads again whenever os.TempDir changes, so a program that sets TMPDIR after Run gets \"\" (the new folder has no report), and back in the application's folder Run has emptied the file: the report is lost (severity 2, regression 168dcf2)")
	application, report := applicationWithReport(test)
	folder := test.TempDir() // os.TempDir before goStartMain
	reports := &crashReports{folder: func() string { return folder }}
	reports.lastReport()
	folder = application    // goStartMain
	reports.keep()          // Run
	folder = test.TempDir() // the program's own TMPDIR
	if last := reports.lastReport(); last != report {
		test.Errorf("after the program moved TMPDIR the last crash is %q, want the report", last)
	}
}

// Asked from many goroutines while Run reads and empties the file, LastCrash gives every one of
// them the report: none reads the file Run has just emptied.
func TestTheLastCrashAskedWhileRunEmptiesTheFileIsTheReport(test *testing.T) {
	application, report := applicationWithReport(test)
	reports := &crashReports{folder: func() string { return application }}
	const askers = 16
	answers := make([]string, askers)
	var waiting sync.WaitGroup
	for index := range askers {
		waiting.Go(func() { answers[index] = reports.lastReport() })
	}
	reports.keep()
	waiting.Wait()
	for index, answer := range answers {
		if answer != report {
			test.Errorf("asker %d got %q, want the report", index, answer)
		}
	}
}
