package waterfile

import (
	"fmt"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/gltf"
)

// Each way a tide cannot be read returns InvalidTide, which a program checks by its code.
func TestEveryTideThatCannotBeReadIsInvalidTide(test *testing.T) {
	if name := InvalidTide.Name(); name != "waterfile.invalid-tide" {
		test.Errorf("InvalidTide is named %q", name)
	}
	cases := map[string]map[string]any{
		"sides that are not whole":    {"columns": 2.5, "rows": 2.9},
		"no rows":                     {"columns": 2},
		"no columns":                  {"columns": 0, "rows": 4},
		"sides below zero":            {"columns": -2, "rows": -3},
		"a side past a 32-bit int":    {"columns": 4294967300.0, "rows": 1},
		"a side that is not a number": {"columns": "two", "rows": 2},
	}
	for name, variation := range cases {
		if _, err := tideFrom(variation, gltf.File{}); !failure.Is(err, InvalidTide) {
			test.Errorf("a tide with %s was read with %v, want %s", name, err, InvalidTide.Name())
		}
	}
}

// A side that is a long text is named in a few words in the error, not quoted whole: a file's
// text of 100 KB would make an error of 100 KB.
func TestALongSideIsNotQuotedWholeInTheError(test *testing.T) {
	long := strings.Repeat("a", 100_000)
	_, err := tideFrom(map[string]any{"columns": long, "rows": 1}, gltf.File{})
	if err == nil || len(err.Error()) > len(long)/10 {
		test.Errorf("an error of %d bytes for a side of %d; want a few words", len(fmt.Sprint(err)), len(long))
	}
}
