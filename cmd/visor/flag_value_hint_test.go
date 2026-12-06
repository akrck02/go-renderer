package main

import (
	"os"
	"strings"
	"testing"
)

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
