package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A session that ends early, here on a sample that does not exist, still finishes its CPU profile
// before run returns, so main's os.Exit, which skips deferred calls, has nothing left to skip.
func TestAnEarlyExitStillWritesTheCPUProfile(test *testing.T) {
	profile := filepath.Join(test.TempDir(), "cpu.prof")
	if code := run([]string{"-cpu-profile", profile, "-sample", "nowhere"}); code != usageFailed {
		test.Fatalf("run gave exit code %d; want %d", code, usageFailed)
	}
	if information, err := os.Stat(profile); err != nil || information.Size() == 0 {
		test.Fatalf("the profile is empty or missing (%v)", err)
	}
}

// A scene that cannot be opened, here a file that is not there, ends with usageFailed, as the exit
// codes say; failed is kept for the session or its CPU profile.
func TestAFileThatDoesNotLoadEndsWithUsageFailed(test *testing.T) {
	missing := filepath.Join(test.TempDir(), "missing.glb")
	if code := run([]string{missing}); code != usageFailed {
		test.Fatalf("run gave exit code %d; want %d", code, usageFailed)
	}
}
