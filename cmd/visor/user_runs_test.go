package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Hunter q, round 47: the visor run as a user runs it, a process with a window (under xvfb), so
// that a crash, a hang or a signal is seen as the user sees it: an exit code and what is printed.

// screenTests names the variable that lets tests open windows, as in windowloop.
const screenTests = "GO_RENDERER_SCREEN_TESTS"

// longestRun is how long a run that should end by itself may take.
const longestRun = 10 * time.Second

// builtVisor builds the visor into the test's folder, or skips without a screen.
func builtVisor(test *testing.T) string {
	test.Helper()
	if os.Getenv(screenTests) == "" {
		test.Skip("opens a window: run with " + screenTests + "=1 (under xvfb-run)")
	}
	binary := filepath.Join(test.TempDir(), "visor")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		test.Fatalf("building the visor: %v\n%s", err, output)
	}
	return binary
}

// runVisor runs the visor with arguments, and gives its exit code (-1 when it had to be stopped)
// and everything it printed.
func runVisor(test *testing.T, binary string, arguments ...string) (int, string) {
	test.Helper()
	context, cancel := context.WithTimeout(context.Background(), longestRun)
	defer cancel()
	command := exec.CommandContext(context, binary, arguments...)
	var printed bytes.Buffer
	command.Stdout, command.Stderr = &printed, &printed
	err := command.Run()
	if context.Err() != nil {
		return -1, printed.String()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), printed.String()
	}
	if err != nil {
		test.Fatal(err)
	}
	return 0, printed.String()
}

// A window size of 0 or less is a mistake on the command line: the usage code, said in words, not
// a panic from GLFW (0) or a C assertion that aborts (negative).
func TestAWindowSizeOfZeroOrLessEndsWithTheUsageCode(test *testing.T) {
	test.Skip("hunter: -width 0 panics in glfw.CreateWindow and -width -5 aborts on a C assertion (severity 3)")
	binary := builtVisor(test)
	capture := filepath.Join(test.TempDir(), "frame.png")
	for _, size := range [][]string{{"-width", "0", "-height", "0"}, {"-width", "-5"}} {
		code, printed := runVisor(test, binary, append(size, "-sample", "island", "-capture", capture)...)
		if code != usageFailed || strings.Contains(printed, "panic:") || strings.Contains(printed, "Assertion") {
			test.Errorf("visor %v ended with %d and printed:\n%s", size, code, printed)
		}
	}
}

// A benchmark of no frames, or fewer, is a mistake: the usage code, not a session that opens and
// waits for someone to close it.
func TestABenchmarkOfNoFramesEndsWithTheUsageCode(test *testing.T) {
	test.Skip("hunter: -benchmark 0 or -3 is taken as no benchmark and opens a session that never ends by itself (severity 1)")
	binary := builtVisor(test)
	for _, frames := range []string{"0", "-3"} {
		if code, printed := runVisor(test, binary, "-sample", "island", "-benchmark", frames); code != usageFailed {
			test.Errorf("visor -benchmark %s ended with %d and printed:\n%s", frames, code, printed)
		}
	}
}

// A capture with a zoom that is not a number still captures and ends: -zoom NaN is taken as no
// zoom, as 0 and negative zooms are.
func TestACaptureWithAZoomThatIsNotANumberEnds(test *testing.T) {
	test.Skip("hunter: -zoom NaN passes zoomOrOne (NaN <= 0 is false) and the capture never ends (severity 1)")
	binary := builtVisor(test)
	capture := filepath.Join(test.TempDir(), "frame.png")
	if code, printed := runVisor(test, binary, "-sample", "island", "-zoom", "NaN", "-capture", capture); code != 0 {
		test.Errorf("visor -zoom NaN -capture ended with %d (-1: stopped after %v) and printed:\n%s", code, longestRun, printed)
	}
}

// A session interrupted with Ctrl-C (SIGINT), the usual way to end one started from a terminal,
// still writes its CPU profile: what was measured until then is what the profile is for.
func TestAnInterruptedSessionStillWritesItsCPUProfile(test *testing.T) {
	test.Skip("hunter: SIGINT ends the visor with 130 before the deferred StopCPUProfile, leaving an empty profile (severity 2)")
	binary := builtVisor(test)
	profile := filepath.Join(test.TempDir(), "cpu.prof")
	command := exec.Command(binary, "-sample", "island", "-cpu-profile", profile)
	if err := command.Start(); err != nil {
		test.Fatal(err)
	}
	time.Sleep(3 * time.Second) // the window is open and drawing
	if err := command.Process.Signal(syscall.SIGINT); err != nil {
		test.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- command.Wait() }()
	select {
	case <-ended:
	case <-time.After(longestRun):
		command.Process.Kill()
		test.Fatal("the visor did not end after SIGINT")
	}
	if information, err := os.Stat(profile); err != nil || information.Size() == 0 {
		test.Errorf("after Ctrl-C the profile is empty or missing (%v)", err)
	}
}

// A capture into a path that is a folder fails as a session, with the frame-not-saved code.
func TestACaptureIntoAFolderFailsWithItsCode(test *testing.T) {
	binary := builtVisor(test)
	folder := test.TempDir()
	code, printed := runVisor(test, binary, "-sample", "island", "-capture", folder)
	if code != failed || !strings.Contains(printed, "opengl.frame-not-saved") {
		test.Errorf("a capture into a folder ended with %d and printed:\n%s", code, printed)
	}
}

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
	test.Skip("hunter: an unknown sample and a profile that cannot be written are printed as bare text, without a code (severity 1)")
	folder := test.TempDir()
	cases := [][]string{
		{"-sample", "nowhere"},
		{"-cpu-profile", filepath.Join(folder, "missing", "cpu.prof"), "-sample", "island"},
		{filepath.Join(folder, "missing.glb")},
	}
	for _, arguments := range cases {
		printed := printedBy(test, arguments...)
		if !errorCode.MatchString(printed) {
			test.Errorf("visor %v printed %q, without a code", arguments, printed)
		}
	}
}
