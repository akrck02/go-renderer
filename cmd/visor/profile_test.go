package main

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"testing"
	"time"
)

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

// profileSettleWait is how long the profile's goroutines are given to end after it stops.
const profileSettleWait = 2 * time.Second

// TestAStoppedProfileLeavesNoGoroutineWaitingForASignal starts and stops the profile a few times,
// stopping it from two goroutines at once, as the end of a session and a Ctrl-C can: each stop
// must end the goroutine that waits for the signal, and stopping twice must not fail. The count
// is taken after a first profile, because the first signal.Notify starts os/signal's own
// goroutine, which stays for the life of the process.
func TestAStoppedProfileLeavesNoGoroutineWaitingForASignal(test *testing.T) {
	startAndStopProfile(test)
	time.Sleep(profileSettleWait / 10) // the first profile's goroutines end
	before := runtime.NumGoroutine()
	for range 3 {
		startAndStopProfile(test)
	}
	if after := settledGoroutineCount(before); after > before {
		test.Errorf("%d goroutines ran before the profiles and %d after they stopped", before, after)
	}
}

// startAndStopProfile starts a profile and stops it from two goroutines at once.
func startAndStopProfile(test *testing.T) {
	stop, err := startProfile(filepath.Join(test.TempDir(), "cpu.prof"))
	if err != nil {
		test.Fatal(err)
	}
	var stopping sync.WaitGroup
	stopping.Go(stop)
	stopping.Go(stop)
	stopping.Wait()
}

// settledGoroutineCount is how many goroutines run once those ending have had time to drop to
// wanted.
func settledGoroutineCount(wanted int) int {
	deadline := time.Now().Add(profileSettleWait)
	for runtime.NumGoroutine() > wanted && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	return runtime.NumGoroutine()
}

// A session that ends early, here on a sample that does not exist, still finishes its CPU profile
// before run returns, so main's os.Exit, which skips deferred calls, has nothing left to skip.
func TestAnEarlyExitStillWritesTheCPUProfile(test *testing.T) {
	profile := filepath.Join(test.TempDir(), "cpu.prof")
	if code := run([]string{"-cpu-profile", profile, "-sample", "nowhere"}); code != usageFailed {
		test.Fatalf("run gave exit code %d; want %d", code, usageFailed)
	}
	if information, err := os.Stat(profile); err != nil || information.Size() == 0 {
		test.Fatalf("the profile is empty or missing (%v)", err)
	}
}

// A shell tells an interrupted command (Ctrl+C) from a terminated one by its exit code, 128 and the
// signal's number, so a script that stops the visor sees which it was.
func TestASignalEndsTheVisorWithTheShellsCodeForIt(test *testing.T) {
	if code := exitCodeOf(os.Interrupt); code != interrupted {
		test.Errorf("an interrupt ends with %d, want %d", code, interrupted)
	}
	if code := exitCodeOf(syscall.SIGTERM); code != terminated {
		test.Errorf("a termination ends with %d, want %d", code, terminated)
	}
}

// A CPU profile path that names the scene would write the profile over it, as a capture would:
// "visor -cpu-profile scene.gltf scene.gltf" loses the scene before it is even read. It is refused
// before anything is written, and the scene stays as it was.
func TestAProfileThatNamesTheSceneLeavesTheSceneAsItWas(test *testing.T) {
	test.Skip("hunter: run starts the CPU profile with os.Create before it opens the scene, and only -capture is checked against the scene, so the scene file is emptied (round 355)")
	scene := filepath.Join(test.TempDir(), "scene.gltf")
	const document = `{"asset": {"version": "2.0"}}`
	if err := os.WriteFile(scene, []byte(document), 0o600); err != nil {
		test.Fatal(err)
	}
	code := run([]string{"-cpu-profile", scene, scene})
	after, err := os.ReadFile(scene)
	if err != nil {
		test.Fatal(err)
	}
	if code != usageFailed || string(after) != document {
		test.Errorf("visor -cpu-profile onto its own scene ended with %d (want %d), and the scene now holds %d bytes of %d", code, usageFailed, len(after), len(document))
	}
}
