package scene

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

func TestNoticesFadeAndGo(test *testing.T) {
	overlay := &Overlay{NoticeDuration: 4}
	overlay.AddNotice("anchor", "first boat in", graphics.Vector{})
	overlay.Advance(1)
	overlay.AddNotice("sailboat", "second boat in", graphics.Vector{})
	visible := overlay.VisibleNotices()
	if len(visible) != 2 || visible[0].Text != "second boat in" || visible[0].Opacity != 1 {
		test.Fatalf("newest first and fully shown: %+v", visible)
	}
	overlay.Advance(2.5) // the first is 3.5 s old: half way through its last second
	visible = overlay.VisibleNotices()
	if visible[1].Opacity < 0.45 || visible[1].Opacity > 0.55 {
		test.Fatalf("the older notice should be fading, opacity %v", visible[1].Opacity)
	}
	overlay.Advance(1)
	if len(overlay.Notices) != 1 || overlay.Notices[0].Text != "second boat in" {
		test.Fatalf("the first notice should be gone: %+v", overlay.Notices)
	}
}

func TestOnlyTheNewestNoticesShow(test *testing.T) {
	overlay := &Overlay{MaximumNotices: 2}
	for _, text := range []string{"one", "two", "three"} {
		overlay.AddNotice("", text, graphics.Vector{})
	}
	visible := overlay.VisibleNotices()
	if len(visible) != 2 || visible[0].Text != "three" || visible[1].Text != "two" {
		test.Fatalf("expected three and two, got %+v", visible)
	}
}

func TestLabelsComeAndGo(test *testing.T) {
	overlay := &Overlay{}
	lighthouse, boat := &Label{Text: "lighthouse"}, &Label{Icon: "sailboat"}
	overlay.AddLabel(lighthouse)
	overlay.AddLabel(boat)
	overlay.RemoveLabel(lighthouse)
	if len(overlay.Labels) != 1 || overlay.Labels[0] != boat {
		test.Fatalf("only the boat should stay")
	}
	if (&Label{}).IsEmpty() == false || boat.IsEmpty() {
		test.Fatalf("a label with an icon is not empty")
	}
}

func TestWorldTransformsFollowTheirParentsAndHidingHidesChildren(test *testing.T) {
	mast := &Node{Name: "mast", Transform: graphics.Translate(graphics.Vector{0, 2, 0, 0})}
	boat := &Node{Name: "boat", Transform: graphics.Translate(graphics.Vector{10, 0, 0, 0}), Children: []*Node{mast}}
	hidden := &Node{Name: "buoy", Hidden: true}
	harbour := &Scene{Nodes: []*Node{boat, hidden}}
	transforms := harbour.WorldTransforms(map[*Node]bool{mast: true, hidden: true})
	origin := transforms[mast].Apply(graphics.Vector{0, 0, 0, 1})
	if origin[0] != 10 || origin[1] != 2 {
		test.Fatalf("the mast should be at (10, 2), got %v", origin)
	}
	if _, found := transforms[hidden]; found {
		test.Fatalf("hidden nodes have no anchor")
	}
}

func TestAMeshTopIsItsHighestPoint(test *testing.T) {
	mesh := &Mesh{Positions: []float32{0, 1, 0, 0, 3, 0, 0, -2, 0}}
	if mesh.Top() != 3 || (*Mesh)(nil).Top() != 0 {
		test.Fatalf("top %v", mesh.Top())
	}
}

// A renderer lists the notices every frame, so appending them to last frame's slice again
// allocates nothing, and gives what VisibleNotices gives.
func TestAppendingVisibleNoticesAgainAllocatesNothing(test *testing.T) {
	overlay := &Overlay{MaximumNotices: 2}
	for _, text := range []string{"one", "two", "three"} {
		overlay.AddNotice("", text, graphics.Vector{})
	}
	visible := overlay.AppendVisibleNotices(nil)
	if !slices.Equal(visible, overlay.VisibleNotices()) {
		test.Fatalf("appended %+v, want %+v", visible, overlay.VisibleNotices())
	}
	if allocations := testing.AllocsPerRun(10, func() { visible = overlay.AppendVisibleNotices(visible[:0]) }); allocations != 0 {
		test.Fatalf("listing the notices again allocated %v times", allocations)
	}
}

// A label or an overlay is empty only when it has nothing at all: a badge alone is drawn, and so
// is a header alone.
func TestABadgeOrAHeaderAloneIsNotEmpty(test *testing.T) {
	if (&Label{Badge: "3"}).IsEmpty() {
		test.Error("a label with only a badge says it is empty")
	}
	if (&Overlay{Header: []HeaderLine{{Text: "12:00"}}}).IsEmpty() {
		test.Error("an overlay with only a header says it is empty")
	}
}

// A notice shorter than the fade fades over its whole life: halfway through it is half clear.
// A notice from the clock's future is still shown whole.
func TestANoticeShorterThanTheFadeFadesFromTheStart(test *testing.T) {
	short := noticeFadeSeconds / 2
	if opacity := noticeOpacity(short/2, short); opacity != 0.5 {
		test.Errorf("halfway through a short notice its opacity is %v, want 0.5", opacity)
	}
	if opacity := noticeOpacity(-1, DefaultNoticeSeconds); opacity != 1 {
		test.Errorf("a notice from the future has an opacity of %v, want 1", opacity)
	}
}
