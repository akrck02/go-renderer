package crashreport

import (
	"os"
	"path/filepath"
	"testing"
)

// LastCrash promises the report of the last run's crash, or "" when it ended well. A run that
// asks for it on main's first line and then ends before Run (it crashes while it sets up, or it
// returns) reads the report and leaves the file as it was, for only Run empties it: the run
// after it is handed the same report again, as if the run between had crashed the same way.
func TestARunThatEndsBeforeRunDoesNotHandItsReportOnAgain(test *testing.T) {
	test.Skip("hunter: a run that never reaches Run leaves the last crash for the next run too (round 207)")
	folder := test.TempDir()
	report := "panic: the drawing fell over"
	if err := os.WriteFile(filepath.Join(folder, crashFileName), []byte(report), 0o600); err != nil {
		test.Fatal(err)
	}
	inFolder := func() string { return folder }
	first := New(inFolder)
	if last := first.LastReport(); last != report {
		test.Fatalf("the run after the crash got %q, want its report", last)
	}
	// that run ends here, before Run; the next one starts
	if last := New(inFolder).LastReport(); last == report {
		test.Errorf("the run after one that never reached Run got the same report again: %q", last)
	}
}
