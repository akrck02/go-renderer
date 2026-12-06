package android

import (
	"os"
	"path/filepath"
	"runtime/debug"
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
	reports := &crashReports{folder: func() string { return folder }}
	if before := reports.lastReport(); before != report {
		test.Errorf("before Run the last crash is %q, want %q", before, report)
	}
	reports.keep()
	test.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })
	if after := reports.lastReport(); after != report {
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
	reports := &crashReports{folder: func() string { return folder }}
	reports.keep()
	test.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })
	if last := reports.lastReport(); last != "panic: out of range" {
		test.Errorf("the last crash is %q after Run, want the report the file held", last)
	}
}
