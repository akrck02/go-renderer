package keyreading

import (
	"os"
	"strings"
	"testing"
)

// Hunter q, round 225: Press's comment sends a reader to the android package's input.go for where
// the drawing thread reads key events. Since the split of android's long files they are read in
// key_events.go, and input.go holds the pointers alone, so the comment points at the wrong file.
func TestTheFilePressesCommentNamesMakesThePresses(test *testing.T) {
	test.Skip("hunter: Press's comment names input.go, but key events are read in key_events.go since the split (round 225)")
	source, err := os.ReadFile("reading.go")
	if err != nil {
		test.Fatal(err)
	}
	const named = "the android package's input.go"
	if !strings.Contains(string(source), named) {
		return // the comment no longer names a file
	}
	android, err := os.ReadFile("../../input.go")
	if err != nil {
		test.Fatal(err)
	}
	if !strings.Contains(string(android), "keyreading.Press{") {
		test.Errorf("Press's comment says presses are made in %s, but no keyreading.Press is made there", named)
	}
}
