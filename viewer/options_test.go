package viewer

import (
	"flag"
	"os"
	"strings"
	"testing"
)

// TestTheViewerGuideListsEveryFlag keeps the guide's table of options true: each flag the viewer
// registers has a row of its own there, and the table names no flag that does not exist.
func TestTheViewerGuideListsEveryFlag(test *testing.T) {
	guide, err := os.ReadFile("../docs/4-guides/2-viewer.md")
	if err != nil {
		test.Fatal(err)
	}
	flags := flag.NewFlagSet("visor", flag.ContinueOnError)
	options := DefaultOptions()
	options.RegisterFlags(flags)
	flags.String("cpu-profile", "", "") // cmd/visor's own two
	flags.String("sample", "", "")
	flags.VisitAll(func(each *flag.Flag) {
		if !strings.Contains(string(guide), "| `-"+each.Name+"`") && !strings.Contains(string(guide), "| `-"+each.Name+" ") {
			test.Errorf("the guide's table has no row for -%s", each.Name)
		}
	})
	for line := range strings.SplitSeq(string(guide), "\n") {
		if !strings.HasPrefix(line, "| `-") {
			continue
		}
		name := strings.FieldsFunc(strings.TrimPrefix(line, "| `-"), func(character rune) bool { return character == ' ' || character == '`' })[0]
		if flags.Lookup(name) == nil {
			test.Errorf("the guide's table lists -%s, which is no flag", name)
		}
	}
}
