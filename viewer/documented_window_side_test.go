package viewer

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The viewer's guide is where a user learns which window sides the visor takes. Each side its
// table names as the largest (-width W, -height H: "from 1 to N") must be one the flags take, so
// a user who asks for the documented largest window is not refused as too large.
func TestTheGuidesLargestWindowSideIsOneTheFlagsTake(test *testing.T) {
	guide, err := os.ReadFile("../docs/4-guides/2-viewer.md")
	if err != nil {
		test.Fatal(err)
	}
	row := regexp.MustCompile("(?m)^\\| `-(width|height) [A-Z]` \\|.*from 1 to ([0-9,]+)")
	matches := row.FindAllStringSubmatch(string(guide), -1)
	if len(matches) == 0 {
		test.Skip("the guide names no largest window side")
	}
	for _, match := range matches {
		flagName, largest := match[1], strings.ReplaceAll(match[2], ",", "")
		if _, err := parsedOptions("-"+flagName, largest); err != nil {
			test.Errorf("the guide says -%s goes up to %s, but the flags refuse it: %v", flagName, match[2], err)
		}
	}
}
