package android

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

// Hunter q, round 111: the last crash asked for before the application's folder is known. The
// folder is os.TempDir, which goStartMain points at the application's own folder only as main
// starts; a package's init, or a package-level variable, runs before that, when the library loads.

// A report asked for before the folder is known is not lost: Run, which reads the file in the
// application's folder before emptying it, still gives it to LastCrash. Read once from the wrong
// folder and kept, "" would stand for the whole run, and Run would empty the real report unread.
func TestALastCrashAskedBeforeTheFolderIsKnownIsNotLost(test *testing.T) {
	test.Skip("hunter: lastReport reads once, so a LastCrash asked in an init or a package-level variable (before goStartMain sets TMPDIR) reads the wrong folder and keeps \"\"; Run then empties the real report without reading it, and the crash is lost (severity 2, regression ca3ef2d)")
	before, application := test.TempDir(), test.TempDir() // os.TempDir before goStartMain, and after
	report := "panic: the drawing fell over"
	if err := os.WriteFile(filepath.Join(application, crashFileName), []byte(report), 0o600); err != nil {
		test.Fatal(err)
	}
	folder := before
	reports := &crashReports{folder: func() string { return folder }}
	if early := reports.lastReport(); early != "" {
		test.Fatalf("the folder before goStartMain holds a report: %q", early)
	}
	folder = application // goStartMain sets TMPDIR
	reports.keep()       // Run
	test.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })
	if last := reports.lastReport(); last != report {
		test.Errorf("after Run the last crash is %q, want the report the application's folder held", last)
	}
}
