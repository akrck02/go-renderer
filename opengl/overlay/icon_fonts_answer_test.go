package overlay

import "testing"

// Hunter q, round 111: which icons a painter or a measurer says it has, now that the icon font
// itself answers (once per icon, for each loaded set of fonts) and lucide.Codepoint answers from
// Lucide's whole table.

// Each painter's icon font answers for itself: a painter given a part of Lucide that lacks an icon
// does not stop a later painter, given the whole of it, from drawing that icon.
func TestEachPaintersIconFontAnswersForItself(test *testing.T) {
	if quads, _ := paintedIcon(test, "lucide/lucide-small.ttf", "ship"); quads >= mustDrawnIconQuads(test) {
		test.Fatalf("the cut font drew the ship (%d quads)", quads)
	}
	if quads, warnings := paintedIcon(test, "lucide/lucide.ttf", "ship"); quads != mustDrawnIconQuads(test) || len(warnings) != 0 {
		test.Errorf("after a painter whose font lacks it, the whole Lucide drew the ship in %d quads and warned %q", quads, warnings)
	}
}

// mustDrawnIconQuads is how many quads a label of one icon the font has takes: an anchor's.
func mustDrawnIconQuads(test *testing.T) int {
	test.Helper()
	quads, warnings := paintedIcon(test, "lucide/lucide.ttf", "anchor")
	if len(warnings) != 0 {
		test.Fatalf("the whole Lucide warned about the anchor: %q", warnings)
	}
	return quads
}

// A measurer given the fonts the painter draws with says the painter has an icon only when the
// painter can draw it: an interface that lays a button out by HasIcon would otherwise keep room
// for an icon that never shows. Its comment in package lucide's test says as much: an icon
// HasIcon offers must draw something.
func TestAMeasurerHasOnlyTheIconsItsIconFontDraws(test *testing.T) {
	test.Skip("hunter: Measurer.HasIcon answers from lucide.Codepoint, which now says yes to every name of Lucide's table, so with lucide-small.ttf (or the smallfonts build) it says it has \"ship\", which the painter cannot draw; before 78dc2a2 the smallfonts build said no (severity 1, regression 78dc2a2; no caller found in Go UI, Go UI for Android or remarkdown)")
	measurer, err := NewMeasurer(Fonts{Regular: readFontFile(test, "smallfonts/Go-Regular.ttf"), Icons: readFontFile(test, "lucide/lucide-small.ttf")})
	if err != nil {
		test.Fatal(err)
	}
	if !measurer.HasIcon("anchor") {
		test.Error("the measurer has no anchor, which its icon font draws")
	}
	if measurer.HasIcon("ship") {
		test.Error("the measurer has the ship, which its icon font cannot draw")
	}
}
