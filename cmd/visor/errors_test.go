package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestARefusedFlagIsPrintedAsInvalidFlagWithTheFlagsOwnCode(test *testing.T) {
	for _, arguments := range [][]string{{"-width", "0"}, {"-look-at", "x"}} {
		printed := printedBy(test, arguments...)
		first, _, _ := strings.Cut(printed, "\n")
		if !strings.HasPrefix(first, InvalidFlag.Name()+": ") || !strings.Contains(first, "viewer.") {
			test.Errorf("visor %v began its message with %q", arguments, first)
		}
	}
}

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
