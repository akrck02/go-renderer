package main

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Hunter q, round 79: SIGINT and SIGTERM while the visor loads and while it draws, after 5ec8c21.

// loadingVertices is how many vertices the slow scene has: 72 MB of positions, which the visor
// takes about half a second to read, ten times the wait before the signal.
const loadingVertices = 6_000_000

// signalWhileLoading is how long after its start the visor is signalled while it still loads.
const signalWhileLoading = 50 * time.Millisecond

// slowScene writes a glTF file of one mesh of loadingVertices vertices, and gives its path.
func slowScene(test *testing.T) string {
	test.Helper()
	folder := test.TempDir()
	const bytesPerVertex = 12
	size := loadingVertices * bytesPerVertex
	if err := os.WriteFile(filepath.Join(folder, "slow.bin"), make([]byte, size), 0o600); err != nil {
		test.Fatal(err)
	}
	document := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []any{map[string]any{"uri": "slow.bin", "byteLength": size}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": size}},
		"accessors": []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": loadingVertices,
			"type": "VEC3", "min": []float64{0, 0, 0}, "max": []float64{0, 0, 0}}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0}}}}},
		"nodes":  []any{map[string]any{"mesh": 0}},
		"scenes": []any{map[string]any{"nodes": []any{0}}},
	}
	content, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	path := filepath.Join(folder, "slow.gltf")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		test.Fatal(err)
	}
	return path
}

// signalledExit starts the visor, sends it a signal after a wait, and gives its exit code.
func signalledExit(test *testing.T, command *exec.Cmd, wait time.Duration, signal syscall.Signal) int {
	test.Helper()
	if err := command.Start(); err != nil {
		test.Fatal(err)
	}
	time.Sleep(wait)
	if err := command.Process.Signal(signal); err != nil {
		test.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- command.Wait() }()
	select {
	case err := <-ended:
		if exited, found := errors.AsType[*exec.ExitError](err); found {
			return exited.ExitCode() // -1 when the signal killed it
		}
		if err != nil {
			test.Fatal(err)
		}
		return 0
	case <-time.After(longestRun):
		command.Process.Kill()
		test.Fatalf("the visor did not end after %v", signal)
		return 0
	}
}

// checkWholeProfile fails the test unless the file is a whole profile: pprof writes gzip, so a
// profile cut short does not read to its end.
func checkWholeProfile(test *testing.T, path string) {
	test.Helper()
	file, err := os.Open(path)
	if err != nil {
		test.Fatal(err)
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		test.Fatalf("the profile is not gzip: %v", err)
	}
	if content, err := io.ReadAll(reader); err != nil || len(content) == 0 {
		test.Errorf("the profile does not read to its end (%d bytes, %v)", len(content), err)
	}
}

// signalCodes are the exit codes the viewer guide gives a profiled session each signal ends.
var signalCodes = map[syscall.Signal]int{syscall.SIGINT: interrupted, syscall.SIGTERM: terminated}

// A profiled session signalled while it still loads its scene ends with the signal's code and a
// whole profile. With no display the visor would end with 1 once loaded, so a signal caught late
// is told apart.
func TestASignalWhileLoadingEndsWithItsCodeAndAWholeProfile(test *testing.T) {
	binary := builtVisor(test)
	scene := slowScene(test)
	for signal, want := range signalCodes {
		profile := filepath.Join(test.TempDir(), "cpu.prof")
		command := exec.Command(binary, "-cpu-profile", profile, scene)
		command.Env = append(os.Environ(), "DISPLAY=", "WAYLAND_DISPLAY=")
		if code := signalledExit(test, command, signalWhileLoading, signal); code != want {
			test.Errorf("%v while loading: exit %d, want %d", signal, code, want)
		}
		checkWholeProfile(test, profile)
	}
}

// A profiled session signalled while its window draws ends with the signal's code, as the viewer
// guide says (130 for Ctrl-C, 143 for SIGTERM), and a whole profile.
func TestASignalWhileDrawingEndsWithItsCodeAndAWholeProfile(test *testing.T) {
	binary := builtVisor(test)
	for signal, want := range signalCodes {
		profile := filepath.Join(test.TempDir(), "cpu.prof")
		command := exec.Command(binary, "-sample", "island", "-cpu-profile", profile)
		if code := signalledExit(test, command, 3*time.Second, signal); code != want {
			test.Errorf("%v while drawing: exit %d, want %d", signal, code, want)
		}
		checkWholeProfile(test, profile)
	}
}
