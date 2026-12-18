package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Asking for help is not a mistake: the flags are listed and the visor ends with 0, as every Go
// command does (the flag package's own ExitOnError, which the visor used before, exits 0 for -h).
func TestAskingForHelpEndsWithoutAFailure(test *testing.T) {
	for _, arguments := range [][]string{{"-h"}, {"-help"}} {
		if code := run(arguments); code != 0 {
			test.Errorf("visor %v gave exit code %d; want 0", arguments, code)
		}
	}
}

// A refused flag that names a file that is there (-scene.glb) adds that "--" before it opens it.
// In "visor -capture -shot.png -nope scene.glb", with a -shot.png from an earlier capture beside
// it, the refusal is for -nope: a flag's value is not a scene, only the argument refused may be
// one, so the hint does not name the capture's own file.
func TestTheDashHintNamesNoFlagsValue(test *testing.T) {
	test.Chdir(test.TempDir())
	if err := os.WriteFile("-shot.png", nil, 0o600); err != nil {
		test.Fatal(err)
	}
	if printed := printedBy(test, "-capture", "-shot.png", "-nope", "scene.glb"); strings.Contains(printed, "visor -- -shot.png") {
		test.Errorf("visor -capture -shot.png -nope scene.glb printed:\n%.300s", printed)
	}
}

// The guide says -h lists the visor's options and exits with 0. The visor refuses what comes
// after the scene (visor.extra-arguments), but "visor scene.glb -h", the command line of a person
// who typed the scene and then asked how to go on, still lists them: the help is there also for
// those who do not know yet that flags go first.
func TestAskingForHelpAfterTheSceneStillListsTheOptions(test *testing.T) {
	scene := filepath.Join(test.TempDir(), "scene.glb")
	for _, help := range []string{"-h", "--help"} {
		printed := printedBy(test, scene, help)
		if code := quietExitCode(test, scene, help); code != 0 || !strings.Contains(printed, "-sample") {
			test.Errorf("visor scene.glb %s gave exit code %d and printed:\n%.300s", help, code, printed)
		}
	}
}

// quietExitCode runs the visor with arguments, printing nothing, and gives its exit code.
func quietExitCode(test *testing.T, arguments ...string) int {
	test.Helper()
	discard, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		test.Fatal(err)
	}
	defer discard.Close() // the null device keeps nothing a failed close could lose
	saved := os.Stderr
	os.Stderr = discard
	defer func() { os.Stderr = saved }()
	return run(arguments)
}

// A scene file whose name starts with a dash is read as a flag: "visor -scene.glb" says only
// that no such flag is defined. Go's flag package opens it after "--" (or as ./-scene.glb): when
// a file of that name is there, the words show how to open it.
func TestASceneNamedLikeAFlagIsToldHowToOpenIt(test *testing.T) {
	test.Chdir(test.TempDir())
	if err := os.WriteFile("-scene.glb", nil, 0o600); err != nil {
		test.Fatal(err)
	}
	if printed := printedBy(test, "-scene.glb"); !strings.Contains(printed, "-- -scene.glb") {
		test.Errorf("visor -scene.glb, with the file there, printed:\n%.300s", printed)
	}
}

// After "--" the first argument is the scene, even one named -h: "visor -- -h" opens the file -h,
// and only a help flag after the scene lists the options.
func TestAFileNamedLikeHelpIsTheSceneNotAskingForHelp(test *testing.T) {
	for _, leftOver := range [][]string{{"-h"}, {"-h", "other.glb"}} {
		if asksForHelpAfterTheScene(leftOver) {
			test.Errorf("%v: a scene file named -h is taken for asking for help", leftOver)
		}
	}
	if !asksForHelpAfterTheScene([]string{"-h", "--help"}) {
		test.Error("--help after a scene named -h is not taken for asking for help")
	}
}
