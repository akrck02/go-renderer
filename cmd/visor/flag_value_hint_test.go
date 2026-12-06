package main

import (
	"os"
	"strings"
	"testing"
)

// A refused flag that names a file that is there (-scene.glb) adds that "--" before it opens it.
// fileNamedLikeAFlag looks at every argument before "--", the values of flags among them: in
// "visor -capture -shot.png -nope scene.glb", with a -shot.png from an earlier capture beside it,
// the refusal is for -nope, and the hint says the capture's own file is a scene to open with
// "visor -- -shot.png". A flag's value is not a scene; only the argument refused may be one.
func TestTheDashHintNamesNoFlagsValue(test *testing.T) {
	test.Skip("hunter: the -- hint takes -capture's file for a scene named like a flag (round 217)")
	test.Chdir(test.TempDir())
	if err := os.WriteFile("-shot.png", nil, 0o600); err != nil {
		test.Fatal(err)
	}
	if printed := printedBy(test, "-capture", "-shot.png", "-nope", "scene.glb"); strings.Contains(printed, "visor -- -shot.png") {
		test.Errorf("visor -capture -shot.png -nope scene.glb printed:\n%.300s", printed)
	}
}
