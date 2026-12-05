package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A session that ends early, here on a sample that does not exist, still finishes its CPU profile:
// an empty profile is what os.Exit left when it skipped the deferred stop.
func TestAnEarlyExitStillWritesTheCPUProfile(test *testing.T) {
	directory := test.TempDir()
	program := filepath.Join(directory, "visor")
	if output, err := exec.Command("go", "build", "-o", program, ".").CombinedOutput(); err != nil {
		test.Fatalf("building the visor: %v\n%s", err, output)
	}
	profile := filepath.Join(directory, "cpu.prof")
	err := exec.Command(program, "-cpu-profile", profile, "-sample", "nowhere").Run()
	if exit, isExit := err.(*exec.ExitError); !isExit || exit.ExitCode() != usageFailed {
		test.Fatalf("the visor ended with %v; want exit code %d", err, usageFailed)
	}
	if information, err := os.Stat(profile); err != nil || information.Size() == 0 {
		test.Fatalf("the profile is empty or missing (%v)", err)
	}
}
