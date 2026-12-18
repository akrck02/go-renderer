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

func TestAFileBesideASampleIsExtraArguments(test *testing.T) {
	if _, _, err := openScene("island", []string{"other.glb"}); !errors.Is(err, ExtraArguments) ||
		!strings.Contains(err.Error(), "other.glb") {
		test.Fatalf("%v, not %s naming other.glb", err, ExtraArguments.Name())
	}
}

func TestAProfileInAMissingFolderIsProfileNotStarted(test *testing.T) {
	if _, err := startProfile(filepath.Join(test.TempDir(), "missing", "cpu.prof")); !errors.Is(err, ProfileNotStarted) {
		test.Fatalf("%v, not %s", err, ProfileNotStarted.Name())
	}
}

func TestACommandLineWithNoSceneIsNoScene(test *testing.T) {
	if _, _, err := openScene("", nil); !errors.Is(err, NoScene) {
		test.Fatalf("%v, not %s", err, NoScene.Name())
	}
}

func TestAFileThatCannotBeLoadedIsSceneNotLoaded(test *testing.T) {
	missing := filepath.Join(test.TempDir(), "missing.glb")
	if _, _, err := openScene("", []string{missing}); !errors.Is(err, SceneNotLoaded) {
		test.Fatalf("%v, not %s", err, SceneNotLoaded.Name())
	}
}
