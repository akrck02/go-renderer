package keyreading

import (
	"os"
	"strings"
	"testing"
)

// Hunter q, round 225: Press's comment sends a reader to the android package's file where the
// drawing thread reads key events. After the split of android's long files it still named
// input.go, which holds the pointers alone: the file it names must be the one that makes presses.
func TestTheFilePressesCommentNamesMakesThePresses(test *testing.T) {
	source, err := os.ReadFile("reading.go")
	if err != nil {
		test.Fatal(err)
	}
	const named = "the android package's key_events.go"
	if !strings.Contains(string(source), named) {
		test.Fatalf("Press's comment no longer says %s: name the file that makes presses, and check it here", named)
	}
	android, err := os.ReadFile("../../key_events.go")
	if err != nil {
		test.Fatal(err)
	}
	if !strings.Contains(string(android), "keyreading.Press{") {
		test.Errorf("Press's comment says presses are made in %s, but no keyreading.Press is made there", named)
	}
}
