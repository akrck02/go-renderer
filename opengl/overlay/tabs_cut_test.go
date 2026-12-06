package overlay

import (
	"strings"
	"testing"
)

// A tab is drawn as a space, so a text cut to fit may end at a tab as it may at a space: a name
// and the tabs that line it up ("Total\t\t\t…") keeps the whole name, not one letter fewer.
func TestATextIsCutAtItsTabsAsAtItsSpaces(test *testing.T) {
	test.Skip("hunter: startsCluster refuses a cut before a tab, which is drawn as a space, so the text loses a letter (severity 2, regression 22dfdc6)")
	painter := newTestPainter(test)
	const tabs = 30
	withSpaces := "Total" + strings.Repeat(" ", tabs)
	withTabs := "Total" + strings.Repeat("\t", tabs)
	box := painter.fonts.textWidth([]rune("Total      …"), textFace, 13) // pixels: the name and room after it
	spaced := painter.fonts.fitText(nil, withSpaces, textFace, 13, box)
	tabbed := painter.fonts.fitText(nil, withTabs, textFace, 13, box)
	if len(tabbed) != len(spaced) {
		test.Fatalf("cut to %d pixels, the text with spaces keeps %q, the text with tabs %q", box, string(spaced), string(tabbed))
	}
}
