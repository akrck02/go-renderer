package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// Hunter q, round 88: sizes the window system cannot give.

// A window wider or taller than X11 allows (its sides are 16-bit, 32,767 at most) is refused with
// a code, as a size of 0 is. -width and -height take anything up to math.MaxInt32, and Xlib's own
// error handler ends the process with "X Error of failed request: BadValue" and exit 1: no code,
// and nothing the visor would do on its way out (a CPU profile) is done.
func TestAWindowTooBigForTheWindowSystemIsRefusedWithACode(test *testing.T) {
	test.Skip("hunter: -width 50000 -height 50000 passes the flags (largestWindowSide is math.MaxInt32) and Xlib ends the visor with \"X Error of failed request: BadValue\", exit 1, no code; seen under Xvfb with llvmpipe (X_ShmPutImage), unproven on a real display (severity 2, pre-existing)")
	binary := builtVisor(test)
	capture := filepath.Join(test.TempDir(), "frame.png")
	code, printed := runVisor(test, binary, "-width", "50000", "-height", "50000", "-sample", "island", "-capture", capture)
	if code == 0 || strings.Contains(printed, "X Error") || !errorCode.MatchString(printed) {
		test.Errorf("visor -width 50000 -height 50000 ended with %d and printed:\n%.400s", code, printed)
	}
}

// A size that is a positive number but too big to be a size is refused, and the refusal says so:
// not-positive, the code for 0 and less, tells someone who typed a large positive number the wrong
// thing to fix.
func TestATooLargeWindowSizeIsNotCalledNotPositive(test *testing.T) {
	test.Skip("hunter: -width 99999999999999999999 and -height 1e9 are refused as viewer.not-positive, though both are positive: the message names the wrong mistake (severity 1, pre-existing)")
	for _, size := range []string{"99999999999999999999", "1e9"} {
		if printed := printedBy(test, "-width", size, "-sample", "island"); strings.Contains(printed, "not-positive") {
			test.Errorf("visor -width %s printed %q", size, printed)
		}
	}
}
