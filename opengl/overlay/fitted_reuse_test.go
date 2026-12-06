package overlay

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 81: the fitted texts 7cf6f88 reuses every frame, which hold only until the next
// Paint.

// crowdedOverlay has a header of long lines cut with an ellipsis, notices and labels: more fitted
// text than a painter's first slice holds, so the slice grows while the frame is painted.
func crowdedOverlay(name string) *scene.Overlay {
	overlay := &scene.Overlay{}
	for line := range 6 {
		overlay.Header = append(overlay.Header, scene.HeaderLine{Icon: "map",
			Text: fmt.Sprintf("%s line %d %s", name, line, strings.Repeat("harbour ", 20+line))})
	}
	for notice := range 3 {
		overlay.Notices = append(overlay.Notices, scene.Notice{Text: fmt.Sprintf("%s notice %d %s", name, notice, strings.Repeat("tide ", 30))})
	}
	for label := range 4 {
		overlay.Labels = append(overlay.Labels, &scene.Label{Point: graphics.Vector{float32(label) - 2, 0, 0, 1},
			Text: fmt.Sprintf("%s pier %d %s", name, label, strings.Repeat("north ", 10))})
	}
	return overlay
}

// The fitted texts of one frame are right whether their slice grows while it is painted or was
// already large: a text fitted before the slice grew still reads as it was cut.
func TestFittedTextsStayRightWhenTheirSliceGrowsInAFrame(test *testing.T) {
	growing, roomy := newTestPainter(test), newTestPainter(test)
	roomy.fittedTexts = make([]rune, 0, 1<<16)
	overlay := crowdedOverlay("Brightwater")
	first := slices.Clone(growing.Paint(overlay, nil, testFrame()))
	if cap(growing.fittedTexts) >= 1<<16 {
		test.Fatal("the growing painter's slice did not stay small: the test proves nothing")
	}
	if second := roomy.Paint(overlay, nil, testFrame()); !reflect.DeepEqual(first, second) {
		test.Errorf("a frame whose fitted texts grew their slice paints %d quads, one that had room %d, not the same", len(first), len(second))
	}
}

// Two painters painting in one frame, one after the other and again, keep apart: each paints what
// it paints alone, and a painter's second frame paints what its first did.
func TestTwoPaintersInOneFramePaintWhatEachPaintsAlone(test *testing.T) {
	alone, first, second := newTestPainter(test), newTestPainter(test), newTestPainter(test)
	north, south := crowdedOverlay("North"), crowdedOverlay("South")
	want := slices.Clone(alone.Paint(north, nil, testFrame()))
	for frame := range 2 {
		got := slices.Clone(first.Paint(north, nil, testFrame()))
		second.Paint(south, nil, testFrame())
		if !reflect.DeepEqual(got, want) {
			test.Errorf("frame %d: a painter beside another paints %d quads, alone %d, not the same", frame, len(got), len(want))
		}
	}
}
