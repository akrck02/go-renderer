package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The guide says -h lists the visor's options and exits with 0. Since the visor refuses what
// comes after the scene (visor.extra-arguments), "visor scene.glb -h", the command line of a
// person who typed the scene and then asked how to go on, is refused instead: exit code 2 and
// no option listed, so the help is only there for those who already know flags go first.
func TestAskingForHelpAfterTheSceneStillListsTheOptions(test *testing.T) {
	test.Skip("hunter: -h after the scene is refused as an extra argument, and lists nothing (round 214)")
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
// that no such flag is defined. Go's flag package opens it after "--" (or as ./-scene.glb), but
// neither the words nor the guide say so, and a person who sees the file there is told it is a
// flag. When a file of that name is there, the words should show how to open it.
func TestASceneNamedLikeAFlagIsToldHowToOpenIt(test *testing.T) {
	test.Skip("hunter: a scene named -scene.glb is refused as an undefined flag, with no word of -- (round 214)")
	test.Chdir(test.TempDir())
	if err := os.WriteFile("-scene.glb", nil, 0o600); err != nil {
		test.Fatal(err)
	}
	if printed := printedBy(test, "-scene.glb"); !strings.Contains(printed, "-- -scene.glb") {
		test.Errorf("visor -scene.glb, with the file there, printed:\n%.300s", printed)
	}
}
