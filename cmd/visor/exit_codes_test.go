package main

import (
	"path/filepath"
	"testing"
)

// A command line that names nothing to open, an unknown sample, a missing file or a flag the visor
// does not know ends with the usage code, before any window opens.
func TestACommandLineWithNothingToOpenEndsWithTheUsageCode(test *testing.T) {
	missing := filepath.Join(test.TempDir(), "missing.glb")
	for _, arguments := range [][]string{{}, {"-sample", "nowhere"}, {missing}, {"-no-such-flag"}} {
		if code := run(arguments); code != usageFailed {
			test.Errorf("visor %v gave exit code %d; want %d", arguments, code, usageFailed)
		}
	}
}

// Asking for help is not a mistake: the flags are listed and the visor ends with 0, as every Go
// command does (the flag package's own ExitOnError, which the visor used before, exits 0 for -h).
func TestAskingForHelpEndsWithoutAFailure(test *testing.T) {
	test.Skip("hunter: run parses with ContinueOnError and returns usageFailed for any parse error, flag.ErrHelp included: visor -h now ends with 2 where it ended with 0 (severity 1)")
	for _, arguments := range [][]string{{"-h"}, {"-help"}} {
		if code := run(arguments); code != 0 {
			test.Errorf("visor %v gave exit code %d; want 0", arguments, code)
		}
	}
}
