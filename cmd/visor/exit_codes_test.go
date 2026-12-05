package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"testing"
)

// A command line that names nothing to open, or a sample that does not exist, ends with the usage
// code, before any window opens.
func TestACommandLineWithNothingToOpenEndsWithTheUsageCode(test *testing.T) {
	program := filepath.Join(test.TempDir(), "visor")
	if output, err := exec.Command("go", "build", "-o", program, ".").CombinedOutput(); err != nil {
		test.Fatalf("building the visor: %v\n%s", err, output)
	}
	for _, arguments := range [][]string{{}, {"-sample", "nowhere"}, {filepath.Join(test.TempDir(), "missing.glb")}} {
		err := exec.Command(program, arguments...).Run()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != usageFailed {
			test.Errorf("visor %v ended with %v; want exit code %d", arguments, err, usageFailed)
		}
	}
}
