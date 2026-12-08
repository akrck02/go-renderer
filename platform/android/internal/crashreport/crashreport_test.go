package crashreport

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
)

// A program that asks for the last crash on main's first line, before Run, gets it: Run empties
// the file for its own run, and must not take the report away from a program that asks late.
func TestTheLastCrashIsKnownBeforeAndAfterRunEmptiesItsFile(test *testing.T) {
	folder := test.TempDir()
	report := "panic: the drawing fell over"
	if err := os.WriteFile(filepath.Join(folder, crashFileName), []byte(report+"\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	reports := &Reports{folder: func() string { return folder }}
	if before := reports.LastReport(); before != report {
		test.Errorf("before Run the last crash is %q, want %q", before, report)
	}
	reports.Keep()
	test.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })
	if after := reports.LastReport(); after != report {
		test.Errorf("after Run the last crash is %q, want %q", after, report)
	}
	if written, _ := os.ReadFile(filepath.Join(folder, crashFileName)); len(written) != 0 {
		test.Errorf("this run's file starts with %q, want it empty", written)
	}
}

// Run's keeping the reports reads the last one first, even when nothing asked for it before.
func TestRunReadsTheLastCrashBeforeEmptyingItsFile(test *testing.T) {
	folder := test.TempDir()
	if err := os.WriteFile(filepath.Join(folder, crashFileName), []byte("panic: out of range"), 0o600); err != nil {
		test.Fatal(err)
	}
	reports := &Reports{folder: func() string { return folder }}
	reports.Keep()
	test.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })
	if last := reports.LastReport(); last != "panic: out of range" {
		test.Errorf("the last crash is %q after Run, want the report the file held", last)
	}
}

// A report asked for before the folder is known is not lost: Run, which reads the file in the
// application's folder before emptying it, still gives it to LastCrash. Read once from the wrong
// folder and kept, "" would stand for the whole run, and Run would empty the real report unread.
func TestALastCrashAskedBeforeTheFolderIsKnownIsNotLost(test *testing.T) {
	before, application := test.TempDir(), test.TempDir() // os.TempDir before goStartMain, and after
	report := "panic: the drawing fell over"
	if err := os.WriteFile(filepath.Join(application, crashFileName), []byte(report), 0o600); err != nil {
		test.Fatal(err)
	}
	folder := before
	reports := &Reports{folder: func() string { return folder }}
	if early := reports.LastReport(); early != "" {
		test.Fatalf("the folder before goStartMain holds a report: %q", early)
	}
	folder = application // goStartMain sets TMPDIR
	reports.Keep()       // Run
	test.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })
	if last := reports.LastReport(); last != report {
		test.Errorf("after Run the last crash is %q, want the report the application's folder held", last)
	}
}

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
	application, report := applicationWithReport(test)
	folder := test.TempDir() // os.TempDir before goStartMain
	reports := &Reports{folder: func() string { return folder }}
	reports.LastReport()
	folder = application    // goStartMain
	reports.Keep()          // Run
	folder = test.TempDir() // the program's own TMPDIR
	if last := reports.LastReport(); last != report {
		test.Errorf("after the program moved TMPDIR the last crash is %q, want the report", last)
	}
}

// Asked from many goroutines while Run reads and empties the file, LastCrash gives every one of
// them the report: none reads the file Run has just emptied.
func TestTheLastCrashAskedWhileRunEmptiesTheFileIsTheReport(test *testing.T) {
	application, report := applicationWithReport(test)
	reports := &Reports{folder: func() string { return application }}
	const askers = 16
	answers := make([]string, askers)
	var waiting sync.WaitGroup
	for index := range askers {
		waiting.Go(func() { answers[index] = reports.LastReport() })
	}
	reports.Keep()
	waiting.Wait()
	for index, answer := range answers {
		if answer != report {
			test.Errorf("asker %d got %q, want the report", index, answer)
		}
	}
}

// LastCrash promises the report of the last run's crash, or "" when it ended well. A run that
// asks for it on main's first line and then ends before Run (it crashes while it sets up, or it
// returns) reads the report and leaves the file as it was, for only Run empties it: the run
// after it is handed the same report again, as if the run between had crashed the same way.
func TestARunThatEndsBeforeRunDoesNotHandItsReportOnAgain(test *testing.T) {
	folder := test.TempDir()
	report := "panic: the drawing fell over"
	if err := os.WriteFile(filepath.Join(folder, crashFileName), []byte(report), 0o600); err != nil {
		test.Fatal(err)
	}
	inFolder := func() string { return folder }
	first := New(inFolder)
	if last := first.LastReport(); last != report {
		test.Fatalf("the run after the crash got %q, want its report", last)
	}
	// that run ends here, before Run; the next one starts
	if last := New(inFolder).LastReport(); last == report {
		test.Errorf("the run after one that never reached Run got the same report again: %q", last)
	}
}

// crashingChildFolder names the environment variable that makes the test below crash in a
// process of its own, keeping its report in the folder the variable holds.
const crashingChildFolder = "CRASHREPORT_CRASH_INTO"

// A run that crashes after Keep leaves its crash, with its panic's message, in the file for the
// next run's LastReport: a phone shows nothing when an application closes, so the file is the
// only account of what went wrong.
func TestARunThatCrashesAfterKeepLeavesItsReportToTheNext(test *testing.T) {
	if folder := os.Getenv(crashingChildFolder); folder != "" {
		New(func() string { return folder }).Keep()
		panic("the drawing fell over")
	}
	folder := test.TempDir()
	child := exec.Command(os.Args[0], "-test.run=^TestARunThatCrashesAfterKeepLeavesItsReportToTheNext$")
	child.Env = append(os.Environ(), crashingChildFolder+"="+folder)
	if err := child.Run(); err == nil {
		test.Fatal("the child that panics ended well")
	}
	if report := New(func() string { return folder }).LastReport(); !strings.Contains(report, "panic: the drawing fell over") {
		test.Errorf("the next run's last crash is %q, want the panic", report)
	}
}
