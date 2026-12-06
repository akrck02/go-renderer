package main

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Hunter q, round 73: the visor as a person runs it, with odd files, odd numbers and signals.

// writeDocument writes a .glb holding only a JSON document, at path.
func writeDocument(test *testing.T, path string, document map[string]any) {
	test.Helper()
	text, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	for len(text)%4 != 0 {
		text = append(text, ' ')
	}
	container := binary.LittleEndian.AppendUint32(nil, 0x46546C67) // "glTF"
	container = binary.LittleEndian.AppendUint32(container, 2)
	container = binary.LittleEndian.AppendUint32(container, uint32(20+len(text)))
	container = binary.LittleEndian.AppendUint32(container, uint32(len(text)))
	container = binary.LittleEndian.AppendUint32(container, 0x4E4F534A) // "JSON"
	if err := os.WriteFile(path, append(container, text...), 0o644); err != nil {
		test.Fatal(err)
	}
}

// Scenes with nothing to draw (only a camera, only a light, no scene at all) still open and are
// captured, and a path with spaces and letters outside ASCII is read as it is.
func TestScenesWithNothingToDrawAreCaptured(test *testing.T) {
	binary := builtVisor(test)
	folder := filepath.Join(test.TempDir(), "ñandú ☀")
	if err := os.Mkdir(folder, 0o755); err != nil {
		test.Fatal(err)
	}
	documents := map[string]map[string]any{
		"only a camera.glb": {"asset": map[string]any{"version": "2.0"}, "scene": 0, "scenes": []any{map[string]any{"nodes": []int{0}}},
			"cameras": []any{map[string]any{"type": "perspective", "perspective": map[string]any{"yfov": 1, "znear": 0.1}}},
			"nodes":   []any{map[string]any{"camera": 0, "translation": []float32{0, 2, 5}}}},
		"only a light.glb": {"asset": map[string]any{"version": "2.0"}, "extensionsUsed": []string{"KHR_lights_punctual"},
			"extensions": map[string]any{"KHR_lights_punctual": map[string]any{"lights": []any{map[string]any{"type": "point"}}}},
			"scene":      0, "scenes": []any{map[string]any{"nodes": []int{0}}},
			"nodes": []any{map[string]any{"extensions": map[string]any{"KHR_lights_punctual": map[string]any{"light": 0}}}}},
		"nothing.glb": {"asset": map[string]any{"version": "2.0"}},
	}
	for name, document := range documents {
		path := filepath.Join(folder, name)
		writeDocument(test, path, document)
		capture := filepath.Join(folder, name+".png")
		if code, printed := runVisor(test, binary, "-capture", capture, path); code != 0 {
			test.Errorf("visor -capture %q ended with %d and printed:\n%s", name, code, printed)
		}
		if _, err := os.Stat(capture); err != nil {
			test.Errorf("no capture of %q: %v", name, err)
		}
	}
}

// A folder named as the scene is a file that cannot be read: the usage code, with the loader's.
func TestAFolderAsTheSceneEndsWithTheUsageCodeAndFileNotRead(test *testing.T) {
	binary := builtVisor(test)
	for _, arguments := range [][]string{{test.TempDir()}, {"-benchmark", "5", test.TempDir()}} {
		code, printed := runVisor(test, binary, arguments...)
		if code != usageFailed || !strings.Contains(printed, "loaders.file-not-read") {
			test.Errorf("visor %v ended with %d and printed:\n%s", arguments, code, printed)
		}
	}
}

// A -look-at that is not two numbers is refused with the usage code and viewer.invalid-point, as
// the guide says. "NaN,0" is read as a point, the view never settles, and the capture is a black picture.
func TestALookAtThatIsNotANumberIsRefused(test *testing.T) {
	test.Skip("hunter: -look-at NaN,0 is taken as a point: the capture takes many seconds and is all black, exit 0 (severity 1, pre-existing)")
	binary := builtVisor(test)
	capture := filepath.Join(test.TempDir(), "frame.png")
	code, printed := runVisor(test, binary, "-sample", "island", "-walk", "-look-at", "NaN,0", "-capture", capture)
	if code != usageFailed || !strings.Contains(printed, "viewer.invalid-point") {
		test.Errorf("visor -look-at NaN,0 ended with %d and printed:\n%s", code, printed)
	}
}

// A capture ends soon whatever numbers the sun and the walker start at. With an infinite sun
// elevation, or a pitch that is not a number, the view never comes to rest, and frameloop.Settle
// counts each frame asked for at once as one millisecond of its two seconds: 2,000 frames,
// 85 seconds under xvfb, before the picture is taken.
func TestACaptureWithNumbersThatNeverSettleEndsSoon(test *testing.T) {
	test.Skip("hunter: -capture with -sun-elevation Inf or -walk -pitch NaN draws 2,000 frames, over a minute, before it captures (severity 1, pre-existing)")
	binary := builtVisor(test)
	capture := filepath.Join(test.TempDir(), "frame.png")
	for _, numbers := range [][]string{{"-sun-elevation", "Inf"}, {"-walk", "-pitch", "NaN"}} {
		arguments := append(append([]string{"-sample", "island"}, numbers...), "-capture", capture)
		if code, printed := runVisor(test, binary, arguments...); code == -1 {
			test.Errorf("visor %v was still drawing after %v:\n%s", numbers, longestRun, printed)
		}
	}
}

// A session ended with SIGTERM (kill, timeout, a service manager) still writes its CPU profile,
// as one ended with Ctrl-C does. Only SIGINT is caught, so the profile is left empty.
func TestASessionEndedWithSIGTERMStillWritesItsCPUProfile(test *testing.T) {
	test.Skip("hunter: SIGTERM while profiling leaves the CPU profile empty; only Ctrl-C writes it (severity 2, pre-existing)")
	binary := builtVisor(test)
	profile := filepath.Join(test.TempDir(), "cpu.prof")
	command := exec.Command(binary, "-sample", "island", "-cpu-profile", profile)
	if err := command.Start(); err != nil {
		test.Fatal(err)
	}
	time.Sleep(3 * time.Second) // the window is open and drawing
	if err := command.Process.Signal(syscall.SIGTERM); err != nil {
		test.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- command.Wait() }()
	select {
	case <-ended:
	case <-time.After(longestRun):
		command.Process.Kill()
		test.Fatal("the visor did not end after SIGTERM")
	}
	if information, err := os.Stat(profile); err != nil || information.Size() == 0 {
		test.Errorf("after SIGTERM the profile is empty or missing (%v)", err)
	}
}
