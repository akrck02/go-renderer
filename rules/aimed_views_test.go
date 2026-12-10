package rules

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// pointPlusDirection is a view's target written as a point plus a direction: a Target set to
// something.Add(…), or a LookAt whose second point is one.
var pointPlusDirection = regexp.MustCompile(`Target\s*[:=]\s*[\w.]+\.Add\(|LookAt\([^,]+,\s*[\w.]+\.Add\(`)

// authorsPackages are the backends the author writes by hand, which this guard leaves to him.
var authorsPackages = []string{"immediate/", "backend/software/", "backend/vulkan/", "backend/metal/", "backend/webgpu/"}

// A view aimed through a point one unit ahead of another turns as float32 rounds that point: 50 km
// from the origin, by thousandths of a radian, more than a lens's margin and more than a walker's
// heading allows. A view the module aims along a direction (a walker, a headset's covering lens)
// is aimed with viewpoint.Lens.Facing, which places its target as far ahead as the lens stands
// from the origin. A view that looks at a point (an orbit, a map, the examples) sets Target to
// that point, which rounding moves by no more than it moves the point itself.
//
// The guard reads lines, not meaning: it finds a Target or a LookAt's target written on one line as
// a point's .Add(…). A target built in two statements, added up by hand in a Vector{…} or a loop,
// or a LookAt broken over lines passes it. Catching those would take type analysis; review must.
func TestEveryViewIsAimedSoRoundingCannotTurnIt(test *testing.T) {
	for _, path := range moduleSources(test) {
		if startsWithAny(path, authorsPackages) {
			continue
		}
		source, err := os.ReadFile(path)
		if err != nil {
			test.Fatal(err)
		}
		for number, line := range strings.Split(string(source), "\n") {
			if pointPlusDirection.MatchString(line) {
				test.Errorf("%s:%d aims a view as a point plus a direction; use viewpoint.Lens.Facing: %s",
					path, number+1, strings.TrimSpace(line))
			}
		}
	}
}

// startsWithAny tells whether a path starts with one of the prefixes.
func startsWithAny(path string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}
