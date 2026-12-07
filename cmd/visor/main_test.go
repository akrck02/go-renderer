package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// printedBy runs the visor in this process and gives what it printed on stderr.
func printedBy(test *testing.T, arguments ...string) string {
	test.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		test.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = writer
	run(arguments)
	os.Stderr = saved
	writer.Close()
	var printed bytes.Buffer
	if _, err := printed.ReadFrom(reader); err != nil {
		test.Fatal(err)
	}
	return printed.String()
}

// errorCode is an error's code as failure.Define names them: a package, a dot, words joined by
// hyphens, then a colon.
var errorCode = regexp.MustCompile(`(^|: )[a-z0-9]+\.[a-z]+(-[a-z]+)*: `)

// Every failure the visor prints before a window opens starts with a code a program or a person
// can search for, as the scene's own load failures do (loaders.…).
func TestEveryFailureBeforeTheWindowIsPrintedWithItsCode(test *testing.T) {
	folder := test.TempDir()
	cases := [][]string{
		{"-sample", "nowhere"},
		{"-cpu-profile", filepath.Join(folder, "missing", "cpu.prof"), "-sample", "island"},
		{filepath.Join(folder, "missing.glb")},
		{"-width", "0"},
		{"-no-such-flag"},
	}
	for _, arguments := range cases {
		printed := printedBy(test, arguments...)
		if !errorCode.MatchString(printed) {
			test.Errorf("visor %v printed %q, without a code", arguments, printed)
		}
	}
}

// A size that is a positive number but too big to be a size is refused, and the refusal says so:
// not-positive, the code for 0 and less, tells someone who typed a large positive number the wrong
// thing to fix.
func TestATooLargeWindowSizeIsNotCalledNotPositive(test *testing.T) {
	for _, size := range []string{"99999999999999999999", "1e9"} {
		if printed := printedBy(test, "-width", size, "-sample", "island"); strings.Contains(printed, "not-positive") {
			test.Errorf("visor -width %s printed %q", size, printed)
		}
	}
}

// A command line that names nothing to open, an unknown sample, a missing file or a flag the visor
// does not know ends with the usage code, before any window opens.
func TestACommandLineWithNothingToOpenEndsWithTheUsageCode(test *testing.T) {
	missing := filepath.Join(test.TempDir(), "missing.glb")
	for _, arguments := range [][]string{{}, {"-sample", "nowhere"}, {missing}, {"-no-such-flag"}} {
		if code := run(arguments); code != usageFailed {
			test.Errorf("visor %v gave exit code %d; want %d", arguments, code, usageFailed)
		}
	}
}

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

// Go's flag package stops at the first argument that is not a flag, so in "visor scene.glb -walk"
// the -walk is a second scene file. The visor then takes the command line for one that names no
// scene (NoScene) and prints only its usage, which the guide keeps for a missing scene alone: a
// person who named a scene and put a flag after it, or named two scenes, is told nothing of what
// was wrong. Such a command line is refused with a code, and the words name what was left over.
func TestArgumentsAfterTheSceneAreRefusedWithACodeThatNamesThem(test *testing.T) {
	scene := filepath.Join(test.TempDir(), "scene.glb")
	for _, arguments := range [][]string{{scene, "-walk"}, {scene, scene}} {
		printed := printedBy(test, arguments...)
		leftOver := arguments[1]
		if !errorCode.MatchString(printed) || !strings.Contains(printed, leftOver) {
			test.Errorf("visor %v printed, without a code naming %s:\n%.300s", arguments, leftOver, printed)
		}
	}
}
