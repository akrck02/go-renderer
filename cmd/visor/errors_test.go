package main

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestASampleNotBuiltInIsUnknownSample(test *testing.T) {
	if _, _, err := openScene("nowhere", nil); !errors.Is(err, UnknownSample) {
		test.Fatalf("%v, not %s", err, UnknownSample.Name())
	}
}

func TestAProfileInAMissingFolderIsProfileNotStarted(test *testing.T) {
	if _, err := startProfile(filepath.Join(test.TempDir(), "missing", "cpu.prof")); !errors.Is(err, ProfileNotStarted) {
		test.Fatalf("%v, not %s", err, ProfileNotStarted.Name())
	}
}
