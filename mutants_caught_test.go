package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// mutant is a change to one line of a package that breaks what the package promises: the
// package's own tests must fail with it.
type mutant struct {
	promise, file, line, changed string
}

// mutantsTheTestsMiss are what a mutation sweep of sceneplan, input, frameloop, camera and
// android/internal found their tests pass with: each line changed so, a promise of the package's
// doc comments or the docs breaks, and every test of the package still passes.
var mutantsTheTestsMiss = []mutant{
	{"an opaque surface casts a shadow, as the scenes-from-files chapter says",
		"internal/sceneplan/commands.go",
		"return !command.Transparent && command.Material.Kind != scene.UnlitKind",
		"return !command.Transparent && command.Material.Kind == scene.UnlitKind"},
	{"HasInput counts scrolling, a horizontal scroll alone too",
		"input/step.go",
		"state.ScrollDelta != 0 || state.ScrollDeltaX != 0",
		"state.ScrollDelta != 0 && state.ScrollDeltaX != 0"},
	{"a fresh surface is painted even if the frame looks the same as the one shown before",
		"frameloop/paint.go",
		"return fresh || behind || stepped && (app.Unchanged == nil || !app.Unchanged(app))",
		"return fresh && behind || stepped && (app.Unchanged == nil || !app.Unchanged(app))"},
	{"an orbit pans with a right drag",
		"camera/orbit.go",
		"return state.Button(input.MouseRight) || (state.Button(input.MouseLeft) && state.Down(input.KeyShift))",
		"return state.Button(input.MouseRight) && (state.Button(input.MouseLeft) && state.Down(input.KeyShift))"},
	{"Keep makes the Go runtime write this run's crash to the file",
		"android/internal/crashreport/crashreport.go",
		"\tif err != nil {\n\t\treturn // no report this run",
		"\tif err == nil {\n\t\treturn // no report this run"},
	{"FromJava is false when the answer is not a whole picture (its pixels and its sides disagree)",
		"android/internal/emojipicture/emojipicture.go",
		"if width <= 0 || height <= 0 || len(pixels) != width*height {",
		"if width <= 0 || height <= 0 || len(pixels) < width*height {"},
	{"neither a Backspace that takes an accent back nor its release reaches the text field",
		"android/internal/keyreading/reading.go",
		"if !press.Pressed && press.Key == reader.swallowed && press.Key != input.KeyUnknown {",
		"if false {"},
	{"a gesture stream's UP or CANCEL takes any finger still down",
		"android/internal/pointerreading/mouse.go",
		"ended := mouse.inGesture || mouse.gestureFingers != 0",
		"ended := mouse.inGesture"},
	{"pictures 720 lines tall take the high-definition colours",
		"android/internal/videoframe/videoframe.go",
		"if planes.Crop.Dy() >= 720 {",
		"if planes.Crop.Dy() > 720 {"},
}

// A test proves a promise only if it fails when the promise breaks. Each mutant breaks one of a
// package's promises, put in place of its file through go test's -overlay, and the package's
// tests must then fail: today each passes, so the promise holds by luck.
func TestEveryMutantThatBreaksADocumentedPromiseFailsItsPackagesTests(test *testing.T) {
	test.Skip("hunter: nine documented promises (an opaque surface's shadow, a horizontal scroll as input, a fresh surface painted, a right drag panning, a crash kept, a picture refused, a Backspace's release swallowed, a gesture's fingers lifted, HD colours at 720 lines) break with every test still passing (round 246)")
	for _, broken := range mutantsTheTestsMiss {
		source, err := os.ReadFile(filepath.FromSlash(broken.file))
		if err != nil {
			test.Fatal(err)
		}
		if strings.Count(string(source), broken.line) != 1 {
			test.Fatalf("%s: the line to change is not once in the file", broken.file)
		}
		if !packageTestsPassWith(test, broken.file, strings.Replace(string(source), broken.line, broken.changed, 1)) {
			continue
		}
		test.Errorf("%s: its tests pass when this breaks: %s", filepath.Dir(broken.file), broken.promise)
	}
}

// packageTestsPassWith runs the tests of a file's package with the file's content replaced.
func packageTestsPassWith(test *testing.T, file, content string) bool {
	folder := test.TempDir()
	replacement := filepath.Join(folder, filepath.Base(file))
	if err := os.WriteFile(replacement, []byte(content), 0o600); err != nil {
		test.Fatal(err)
	}
	absolute, err := filepath.Abs(filepath.FromSlash(file))
	if err != nil {
		test.Fatal(err)
	}
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {absolute: replacement}})
	if err != nil {
		test.Fatal(err)
	}
	overlayPath := filepath.Join(folder, "overlay.json")
	if err := os.WriteFile(overlayPath, overlay, 0o600); err != nil {
		test.Fatal(err)
	}
	command := exec.Command("go", "test", "-count=1", "-overlay="+overlayPath, "./"+filepath.Dir(file))
	return command.Run() == nil
}
