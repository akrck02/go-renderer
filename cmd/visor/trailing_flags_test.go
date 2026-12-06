package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// Go's flag package stops at the first argument that is not a flag, so in "visor scene.glb -walk"
// the -walk is a second scene file. The visor then takes the command line for one that names no
// scene (NoScene) and prints only its usage, which the guide keeps for a missing scene alone: a
// person who named a scene and put a flag after it, or named two scenes, is told nothing of what
// was wrong. Such a command line is refused with a code, and the words name what was left over.
func TestArgumentsAfterTheSceneAreRefusedWithACodeThatNamesThem(test *testing.T) {
	test.Skip("hunter: a flag after the scene, or a second scene, prints only the usage, without a code (round 212)")
	scene := filepath.Join(test.TempDir(), "scene.glb")
	for _, arguments := range [][]string{{scene, "-walk"}, {scene, scene}} {
		printed := printedBy(test, arguments...)
		leftOver := arguments[1]
		if !errorCode.MatchString(printed) || !strings.Contains(printed, leftOver) {
			test.Errorf("visor %v printed, without a code naming %s:\n%.300s", arguments, leftOver, printed)
		}
	}
}
