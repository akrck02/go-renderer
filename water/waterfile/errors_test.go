package waterfile

import (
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
		"sides that are not whole": {"columns": 2.5, "rows": 1},
		"no rows":                  {"columns": 2},
	}
	for name, variation := range cases {
		if _, err := tideFrom(variation, gltf.File{}); !failure.Is(err, InvalidTide) {
			test.Errorf("a tide with %s was read with %v, want %s", name, err, InvalidTide.Name())
		}
	}
}
