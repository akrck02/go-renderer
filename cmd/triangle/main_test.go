//go:build !js

package main

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// longestRun is how long the triangle may take to refuse its command line: it opens no window
// then, so it ends at once.
const longestRun = 20 * time.Second

// usageCode is the exit code of a command line that is wrong, as the visor's and Go's flag
// package's.
const usageCode = 2

// failureCode is how a failure is printed so a person can search for it: a stable name such as
// visor.invalid-flag, a module and a code joined by a dot.
var failureCode = regexp.MustCompile(`\b[a-z]+\.[a-z]+(-[a-z]+)+\b`)

// The triangle's command line is refused as the visor's is: with the usage code and a failure
// code a person can search for. An unknown backend and anything after the flags (a file named
// as if the triangle opened one, a mistyped flag after a word) are both mistakes, not something
// to pass over in silence. The software backend is named so that nothing opens a window.
func TestAWrongCommandLineEndsWithTheUsageCodeAndAFailureCode(test *testing.T) {
	binary := filepath.Join(test.TempDir(), "triangle")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		test.Fatalf("building the triangle: %v\n%s", err, output)
	}
	for _, arguments := range [][]string{{"-backend", "nowhere"}, {"-backend", "software", "scene.glb"}} {
		code, printed := runTriangle(test, binary, arguments...)
		if code != usageCode || !failureCode.MatchString(printed) {
			test.Errorf("triangle %s ended with %d and printed %q; want %d and a failure code", strings.Join(arguments, " "), code, printed, usageCode)
		}
	}
}

// Each refusal has its own code, which programs and people check, and names what was refused.
func TestAnUnknownBackendAndLeftOverWordsHaveTheirOwnCodes(test *testing.T) {
	if _, _, err := backendOfCommandLine("nowhere", nil); !errors.Is(err, UnknownBackend) || !strings.Contains(err.Error(), "nowhere") {
		test.Errorf("an unknown backend gave %v; want %s naming it", err, UnknownBackend.Name())
	}
	if _, _, err := backendOfCommandLine("software", []string{"scene.glb"}); !errors.Is(err, ExtraArguments) || !strings.Contains(err.Error(), "scene.glb") {
		test.Errorf("a word after the flags gave %v; want %s naming it", err, ExtraArguments.Name())
	}
	if _, _, err := backendOfCommandLine("software", nil); err != nil {
		test.Errorf("the software backend gave %v", err)
	}
}

// runTriangle runs the triangle with arguments, and gives its exit code (-1 when it had to be
// stopped) and everything it printed.
func runTriangle(test *testing.T, binary string, arguments ...string) (int, string) {
	test.Helper()
	context, cancel := context.WithTimeout(context.Background(), longestRun)
	defer cancel()
	output, err := exec.CommandContext(context, binary, arguments...).CombinedOutput()
	if context.Err() != nil {
		return -1, string(output)
	}
	if exit, found := errors.AsType[*exec.ExitError](err); found {
		return exit.ExitCode(), string(output)
	}
	if err != nil {
		test.Fatal(err)
	}
	return 0, string(output)
}
