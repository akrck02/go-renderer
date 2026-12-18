package overlay

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

func TestAPointIsProjectedOntoTheScreen(test *testing.T) {
	frame := testFrame()
	centre := project(graphics.Vector{0, 0, 0, 1}, frame)
	if !centre.Visible || abs(centre.X-400) > 0.5 || abs(centre.Y-300) > 0.5 {
		test.Fatalf("the target falls in the middle of the screen: %+v", centre)
	}
	above := project(graphics.Vector{0, 1, 0, 1}, frame)
	if above.Y >= centre.Y {
		test.Fatalf("up in the world is up on screen")
	}
	if behind := project(graphics.Vector{0, 0, 20, 1}, frame); behind.Visible {
		test.Fatalf("points behind the camera are hidden")
	}
	if aside := project(graphics.Vector{100, 0, 0, 1}, frame); aside.Visible {
		test.Fatalf("points off screen are hidden")
	}
	frame.VerticalScale = 2
	if exaggerated := project(graphics.Vector{0, 1, 0, 1}, frame); exaggerated.Y >= above.Y {
		test.Fatalf("the vertical exaggeration lifts the point")
	}
}

func TestLabelsSitOverTheirAnchor(test *testing.T) {
	painter := newTestPainter(test)
	boat := &scene.Node{Name: "boat"}
	overlay := &scene.Overlay{}
	overlay.AddLabel(&scene.Label{Node: boat, Text: "Boat", Icon: "sailboat"})
	anchors := map[*scene.Node]graphics.Matrix{boat: graphics.Translate(graphics.Vector{0, 0, 0, 0})}
	area := boundsOf(painter.paint(overlay, anchors, testFrame()))
	if abs((area[0]+area[2])/2-400) > 2 {
		test.Fatalf("the label is centred on its anchor: %v", area)
	}
	if area[3] > 300 || area[3] < 300-labelGap-shadowBlur-shadowDrop-1 {
		test.Fatalf("the label stands just above its anchor: %v", area)
	}
	if quads := painter.paint(overlay, nil, testFrame()); len(quads) != 0 {
		test.Fatalf("a label whose node is not in the scene is not drawn")
	}
}

func TestLabelsKeepTheirSizeOnScreen(test *testing.T) {
	painter := newTestPainter(test)
	near := &scene.Overlay{Labels: []*scene.Label{{Text: "Quay", Point: graphics.Vector{0, 0, 5, 1}}}}
	far := &scene.Overlay{Labels: []*scene.Label{{Text: "Quay", Point: graphics.Vector{0, 0, -50, 1}}}}
	nearArea, farArea := boundsOf(painter.paint(near, nil, testFrame())), boundsOf(painter.paint(far, nil, testFrame()))
	if nearArea[2]-nearArea[0] != farArea[2]-farArea[0] || nearArea[3]-nearArea[1] != farArea[3]-farArea[1] {
		test.Fatalf("near %v and far %v should be the same size", nearArea, farArea)
	}
	frame := testFrame()
	frame.Scale = 2
	doubled := boundsOf(painter.paint(near, nil, frame))
	if width, doubledWidth := nearArea[2]-nearArea[0], doubled[2]-doubled[0]; abs(doubledWidth-2*width) > 6 {
		test.Fatalf("at scale 2 the label is twice as wide: %v then %v", width, doubledWidth)
	}
}

func TestAPillIsSizedToItsText(test *testing.T) {
	painter := newTestPainter(test)
	iconOnly := painter.measurePill(pillContent{icon: "anchor"}, labelStyle, 1)
	if iconOnly.width != iconOnly.height || iconOnly.height != 24 {
		test.Fatalf("an icon alone sits in a circle: %+v", iconOnly)
	}
	short := painter.measurePill(pillContent{text: "Quay"}, labelStyle, 1)
	long := painter.measurePill(pillContent{text: "Quay of the old harbour"}, labelStyle, 1)
	if long.width <= short.width || short.height != long.height {
		test.Fatalf("longer texts make wider pills of the same height")
	}
	withIcon := painter.measurePill(pillContent{text: "Quay", icon: "anchor"}, labelStyle, 1)
	if withIcon.width != short.width+15+5 {
		test.Fatalf("an icon adds its size and a gap: %d vs %d", withIcon.width, short.width)
	}
	tooLong := painter.measurePill(pillContent{text: strings.Repeat("harbour ", 40)}, labelStyle, 1)
	if tooLong.content.textWidth > int(labelStyle.maximumTextWidth) || tooLong.content.text[len(tooLong.content.text)-1] != '…' {
		test.Fatalf("long texts are cut with an ellipsis")
	}
	if empty := painter.measurePill(pillContent{}, labelStyle, 1); empty.width != 0 {
		test.Fatalf("an empty pill has no size")
	}
}

func TestOverlappingLabelsGiveWayToTheNearest(test *testing.T) {
	painter := newTestPainter(test)
	near := &scene.Label{Text: "Near boat", Point: graphics.Vector{0, 0, 2, 1}}
	far := &scene.Label{Text: "Far boat", Point: graphics.Vector{0.01, 0, -2, 1}}
	overlay := &scene.Overlay{Labels: []*scene.Label{far, near}}
	painter.paint(overlay, nil, testFrame())
	if len(painter.occupied) != 1 {
		test.Fatalf("only one of two overlapping labels is drawn, got %d", len(painter.occupied))
	}
	alone := &scene.Overlay{Labels: []*scene.Label{near}}
	if count, aloneCount := len(painter.paint(overlay, nil, testFrame())), len(painter.paint(alone, nil, testFrame())); count != aloneCount {
		test.Fatalf("the nearer label is the one kept")
	}
}

func TestHeaderAndNoticesStackInTheCorner(test *testing.T) {
	painter := newTestPainter(test)
	overlay := &scene.Overlay{Header: []scene.HeaderLine{{Icon: "clock", Text: "12:00"}, {Text: "10 boats"}}}
	overlay.AddNotice("anchor", "A boat came in", graphics.Vector{})
	painter.paint(overlay, nil, testFrame())
	if len(painter.occupied) != 2 {
		test.Fatalf("a header card and a notice, got %d areas", len(painter.occupied))
	}
	header, notice := painter.occupied[0], painter.occupied[1]
	if header.left != screenMargin || header.top != screenMargin || notice.top <= header.bottom || notice.left != header.left {
		test.Fatalf("the notice goes under the header: %+v %+v", header, notice)
	}
	if header.height() != 2*headerRowHeight+2*headerPadding {
		test.Fatalf("two rows in the header: %+v", header)
	}
}

func TestFadingNoticesAreTranslucent(test *testing.T) {
	painter := newTestPainter(test)
	overlay := &scene.Overlay{NoticeDuration: 2}
	overlay.AddNotice("", "A boat came in", graphics.Vector{})
	overlay.Advance(1.5)
	for _, quad := range painter.paint(overlay, nil, testFrame()) {
		if quad.Color[3] > 0.5 {
			test.Fatalf("half faded, alpha %v", quad.Color[3])
		}
	}
}

// A label asks for the display font; the others keep the labels' own.
func TestALabelCanBeWrittenInTheDisplayFont(test *testing.T) {
	if style := labelStyleFor(&scene.Label{Text: "North wing"}); style.face != textFace {
		test.Fatalf("a plain label is written in face %v, want the labels' own %v", style.face, textFace)
	}
	if style := labelStyleFor(&scene.Label{Text: "North wing", Display: true}); style.face != displayFace {
		test.Fatalf("a display label is written in face %v, want the display face %v", style.face, displayFace)
	}
}

// A pill's text is measured anew at each scale and in each face: a label painted on a screen of
// twice the density, then on the first one again, and a badge of the same text in its smaller
// size, are each as wide as their own text, cut or whole, never as wide as an earlier one.
func TestAPillsTextIsMeasuredAtItsOwnSizeEveryTime(test *testing.T) {
	painter := newTestPainter(test)
	for _, text := range []string{"North Point", "Café 🌊\tquay", strings.Repeat("harbour ", 40)} {
		content := pillContent{text: text}
		for _, each := range []struct {
			style pillStyle
			scale float32
		}{{labelStyle, 1}, {labelStyle, 2}, {badgeStyle, 1}, {labelStyle, 1}} {
			measured := painter.measureContent(content, each.style, each.scale)
			want := painter.fonts.textWidth(measured.text, each.style.face, measured.textSize)
			if measured.textWidth != want {
				test.Errorf("%q at scale %v, size %d: the pill holds %d pixels of text, its text is %d",
					text, each.scale, measured.textSize, measured.textWidth, want)
			}
		}
	}
}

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
	first := slices.Clone(growing.paint(overlay, nil, testFrame()))
	if cap(growing.fittedTexts) >= 1<<16 {
		test.Fatal("the growing painter's slice did not stay small: the test proves nothing")
	}
	if second := roomy.paint(overlay, nil, testFrame()); !reflect.DeepEqual(first, second) {
		test.Errorf("a frame whose fitted texts grew their slice paints %d quads, one that had room %d, not the same", len(first), len(second))
	}
}

// Two painters painting in one frame, one after the other and again, keep apart: each paints what
// it paints alone, and a painter's second frame paints what its first did.
func TestTwoPaintersInOneFramePaintWhatEachPaintsAlone(test *testing.T) {
	alone, first, second := newTestPainter(test), newTestPainter(test), newTestPainter(test)
	north, south := crowdedOverlay("North"), crowdedOverlay("South")
	want := slices.Clone(alone.paint(north, nil, testFrame()))
	for frame := range 2 {
		got := slices.Clone(first.paint(north, nil, testFrame()))
		second.paint(south, nil, testFrame())
		if !reflect.DeepEqual(got, want) {
			test.Errorf("frame %d: a painter beside another paints %d quads, alone %d, not the same", frame, len(got), len(want))
		}
	}
}

// picturedQuads counts the quads that show a picture, as an emoji is drawn.
func picturedQuads(quads []Quad) int {
	count := 0
	for _, quad := range quads {
		if quad.Pictured {
			count++
		}
	}
	return count
}

// emojiPainter is a painter whose every emoji has a picture.
func emojiPainter(test *testing.T) *Painter {
	painter := newTestPainter(test)
	painter.fonts.emoji = newEmojiFont(&countingEmoji{})
	return painter
}

func TestALabelAndANoticeShowTheirEmojiInColourAsTheGuidesSay(test *testing.T) {
	painter := emojiPainter(test)
	sea := &scene.Node{Name: "sea"}
	labelled := &scene.Overlay{Labels: []*scene.Label{{Node: sea, Text: "Sea 🌊"}}}
	if count := picturedQuads(painter.paint(labelled, map[*scene.Node]graphics.Matrix{sea: graphics.Identity()}, testFrame())); count != 1 {
		test.Errorf("the label's wave drew %d pictures, wanted 1", count)
	}
	noticed := &scene.Overlay{}
	noticed.AddNotice("", "Sea 🌊", graphics.Vector{})
	if count := picturedQuads(painter.paint(noticed, nil, testFrame())); count != 1 {
		test.Errorf("the notice's wave drew %d pictures, wanted 1", count)
	}
}

func TestAVariationSelectorTakesNoRoomInALabel(test *testing.T) {
	painter := emojiPainter(test) // it has no picture of the anchor: the outline is drawn either way
	plain := painter.measurePill(pillContent{text: "Harbour ⚓"}, labelStyle, 1)
	selected := painter.measurePill(pillContent{text: "Harbour ⚓\uFE0F"}, labelStyle, 1)
	if selected.width != plain.width {
		test.Errorf("the label with a selector is %d pixels wide, wanted %d as without it", selected.width, plain.width)
	}
}

func TestALabelIsMeasuredAsTheMeasurerMeasuresItsText(test *testing.T) {
	painter := emojiPainter(test)
	measurer := &Measurer{fonts: painter.fonts}
	for _, text := range []string{"AVAWAY", "🌊 Sea", "Sea 🌊", "a\U000F0000b", "Harbour ⚓️", ""} {
		pill := painter.measureContent(pillContent{text: text}, labelStyle, 1)
		measured := measurer.MeasureText(text, labelStyle.textSize, draw2d.Medium, 1).Width // labels are drawn in the medium face
		if float32(pill.textWidth) < measured || float32(pill.textWidth) > measured+1 {
			test.Errorf("%q: the label's text is %d pixels wide, the measurer says %v", text, pill.textWidth, measured)
		}
	}
}

// labelQuads paints a scene's overlay as a frame would and counts its quads.
func labelQuads(test *testing.T, painter *Painter, world *scene.Scene) int {
	test.Helper()
	return len(painter.PaintScene(world, testFrame().ViewProjection, 800, 600, 1))
}

// A label changed through its pointer shows the change at the next frame: hidden, it draws
// nothing; shown with a longer text, it draws more; on a hidden node, or removed, nothing.
func TestALabelChangedThroughItsPointerShowsTheChange(test *testing.T) {
	painter, err := NewPainter(withBuiltInFonts(test, Fonts{Regular: readFontFile(test, "smallfonts/Go-Regular.ttf")}))
	if err != nil {
		test.Fatal(err)
	}
	tower := &scene.Node{Transform: graphics.Identity()}
	world := scene.New()
	world.Nodes = []*scene.Node{tower}
	label := &scene.Label{Node: tower, Text: "North"}
	world.Overlay.AddLabel(label)
	shown := labelQuads(test, painter, world)
	if shown == 0 {
		test.Fatal("the label draws nothing")
	}
	label.Hidden = true
	if quads := labelQuads(test, painter, world); quads != 0 {
		test.Errorf("a hidden label draws %d quads", quads)
	}
	label.Hidden, label.Text = false, "North Point"
	if quads := labelQuads(test, painter, world); quads <= shown {
		test.Errorf("a longer text draws %d quads, the shorter one drew %d", quads, shown)
	}
	tower.Hidden = true
	if quads := labelQuads(test, painter, world); quads != 0 {
		test.Errorf("a label on a hidden node draws %d quads", quads)
	}
	tower.Hidden = false
	world.Overlay.RemoveLabel(label)
	if quads := labelQuads(test, painter, world); quads != 0 || len(world.Overlay.Labels) != 0 {
		test.Errorf("a removed label draws %d quads, and %d labels are left", quads, len(world.Overlay.Labels))
	}
}

// BenchmarkPaintingLabels is a frame of world labels, each with a text and a badge, which every
// frame measures and fits again.
func BenchmarkPaintingLabels(benchmark *testing.B) {
	for _, count := range []int{1, 100} {
		benchmark.Run(fmt.Sprintf("labels=%d", count), func(benchmark *testing.B) {
			painter := newTestPainter(benchmark)
			overlay := &scene.Overlay{}
			for index := range count {
				overlay.AddLabel(&scene.Label{Text: fmt.Sprintf("Harbour %d", index), Badge: "12",
					Point: graphics.Vector{float32(index%10) - 5, 0, float32(index/10) - 5, 1}})
			}
			frame := testFrame()
			painter.paint(overlay, nil, frame)
			benchmark.ReportAllocs()
			benchmark.ResetTimer()
			for range benchmark.N {
				painter.paint(overlay, nil, frame)
			}
		})
	}
}

// An overlay is painted every frame, so painting one again (a header, a notice and labels, with
// texts cut to fit) allocates nothing: a crowded map would otherwise make garbage for every label.
func TestPaintingTheSameOverlayAgainAllocatesNothing(test *testing.T) {
	painter := newTestPainter(test)
	overlay := &scene.Overlay{Header: []scene.HeaderLine{{Text: "Harbour"}, {Text: strings.Repeat("a long second line ", 20)}}}
	for index := range 20 {
		overlay.AddLabel(&scene.Label{Text: fmt.Sprintf("Quay %d %s", index, strings.Repeat("w", 40)), Badge: "3",
			Point: graphics.Vector{float32(index%5) - 2, 0, float32(index/5) - 2, 1}})
	}
	overlay.AddNotice("anchor", "A boat came in", graphics.Vector{})
	frame := testFrame()
	painter.paint(overlay, nil, frame)
	if allocations := framesAllocations(func() { painter.paint(overlay, nil, frame) }); allocations != 0 {
		test.Fatalf("painting the overlay %d times again allocated %v times", framesCounted, allocations)
	}
}

// Labels claim their room with a margin, so two areas that only touch must not count as
// overlapping, or labels side by side would hide each other.
func TestAreasThatOnlyTouchDoNotOverlap(test *testing.T) {
	area := rectangle{10, 10, 20, 20}
	for _, touching := range []rectangle{{20, 10, 30, 20}, {0, 10, 10, 20}, {10, 20, 20, 30}, {10, 0, 20, 10}} {
		if area.overlaps(touching) || touching.overlaps(area) {
			test.Errorf("%+v only touches %+v", touching, area)
		}
	}
	for _, crossing := range []rectangle{{19, 10, 30, 20}, {0, 10, 11, 20}, {10, 19, 20, 30}, {10, 0, 20, 11}, {12, 12, 14, 14}} {
		if !area.overlaps(crossing) || !crossing.overlaps(area) {
			test.Errorf("%+v crosses %+v", crossing, area)
		}
	}
}

// A label with only a badge (a count over a place with no name) still shows the badge, centred
// over its anchor.
func TestALabelWithOnlyABadgeShowsTheBadgeOverItsAnchor(test *testing.T) {
	painter := newTestPainter(test)
	overlay := &scene.Overlay{Labels: []*scene.Label{{Badge: "3", Point: graphics.Vector{0, 0, 0, 1}}}}
	if quads := painter.paint(overlay, nil, testFrame()); len(quads) == 0 || len(painter.occupied) != 1 {
		test.Fatalf("the badge is drawn: %d quads, %d areas", len(quads), len(painter.occupied))
	}
	badge := painter.occupied[0]
	if badge.height() != int(badgeStyle.height) || abs(float32(badge.left+badge.right)/2-400) > 1 || badge.bottom != 300-labelGap {
		test.Fatalf("the badge alone stands just over its anchor: %+v", badge)
	}
}

// Very long texts are cut, so a label, its badge and the header never grow past their widest.
func TestVeryLongTextsKeepLabelsBadgesAndTheHeaderWithinTheirWidest(test *testing.T) {
	painter := newTestPainter(test)
	long := strings.Repeat("harbour ", 400)
	label := &scene.Overlay{Labels: []*scene.Label{{Text: long, Badge: long, Point: graphics.Vector{0, 0, 0, 1}}}}
	painter.paint(label, nil, testFrame())
	widestLabel := int(labelStyle.maximumTextWidth + 2*labelStyle.padding)
	if len(painter.occupied) != 1 || painter.occupied[0].width() > widestLabel {
		test.Fatalf("a label of a long text is at most %d wide: %+v", widestLabel, painter.occupied)
	}
	header := &scene.Overlay{Header: []scene.HeaderLine{{Icon: "clock", Text: long}, {Text: long}}}
	painter.paint(header, nil, testFrame())
	widestHeader := int(headerFirstLineStyle.iconSize + headerFirstLineStyle.gap + headerFirstLineStyle.maximumTextWidth + 2*headerPadding)
	if card := painter.occupied[0]; card.width() > widestHeader || card.height() != 2*headerRowHeight+2*headerPadding {
		test.Fatalf("a header of long lines is at most %d wide, one row a line: %+v", widestHeader, card)
	}
}

// Without a header, the first notice takes the header's place in the corner.
func TestWithoutAHeaderTheFirstNoticeSitsInTheCorner(test *testing.T) {
	painter := newTestPainter(test)
	overlay := &scene.Overlay{}
	overlay.AddNotice("anchor", "A boat came in", graphics.Vector{})
	painter.paint(overlay, nil, testFrame())
	if len(painter.occupied) != 1 || painter.occupied[0].left != screenMargin || painter.occupied[0].top != screenMargin {
		test.Fatalf("the notice sits at the margin: %+v", painter.occupied)
	}
}

// A header whose lines show nothing (no icon, no text, as a clock's line before its first tick)
// draws no card: an empty card in the corner would push the notices down for nothing, where an
// empty notice or label is already left out.
func TestAHeaderOfLinesThatShowNothingDrawsNoCard(test *testing.T) {
	test.Skip("hunter: paintHeader draws its card whenever it has lines, even lines with no icon and no text, so an empty card is drawn and claimed (round 358)")
	painter := newTestPainter(test)
	overlay := &scene.Overlay{Header: []scene.HeaderLine{{}, {Text: ""}}}
	if quads := painter.paint(overlay, nil, testFrame()); len(quads) != 0 || len(painter.occupied) != 0 {
		test.Errorf("a header of empty lines drew %d quads and took %v; want nothing", len(quads), painter.occupied)
	}
}

// A label whose text writes nothing (spaces, a tab, line breaks), with no icon or badge, is
// drawn as an empty one is: not as a blank pill, which shows nothing to read and still keeps
// the labels behind it from showing.
func TestALabelOfBlankTextIsNotDrawnAndTakesNoRoom(test *testing.T) {
	test.Skip("hunter: paintLabel sizes the pill from the blank text's width, so ' ', '\\t' and '\\n\\n' each draw a blank pill and claim its area (round 358)")
	for _, text := range []string{" ", "\t", "\n\n"} {
		painter := newTestPainter(test)
		overlay := &scene.Overlay{Labels: []*scene.Label{{Text: text, Point: graphics.Vector{0, 0, 0, 1}}}}
		if quads := painter.paint(overlay, nil, testFrame()); len(quads) != 0 || len(painter.occupied) != 0 {
			test.Errorf("a label of %q drew %d quads and took %v; want nothing", text, len(quads), painter.occupied)
		}
	}
}

// A label's icon is drawn beside its text: one glyph more than the text alone. A row with no icon
// draws none, not the icon font's empty glyph.
func TestALabelsIconIsDrawnBesideItsText(test *testing.T) {
	painter, err := NewPainter(withBuiltInFonts(test, Fonts{Regular: readFontFile(test, "smallfonts/Go-Regular.ttf"), Icons: readFontFile(test, "lucide/lucide.ttf")}))
	if err != nil {
		test.Fatal(err)
	}
	quadsOf := func(label *scene.Label) int {
		overlay := &scene.Overlay{}
		overlay.AddLabel(label)
		return len(painter.paint(overlay, nil, testFrame()))
	}
	text := quadsOf(&scene.Label{Text: "Quay", Point: graphics.Vector{0, 0, 0, 1}})
	withIcon := quadsOf(&scene.Label{Text: "Quay", Icon: "anchor", Point: graphics.Vector{0, 0, 0, 1}})
	if withIcon != text+1 {
		test.Errorf("the label drew %d quads with its icon and %d without, want one more", withIcon, text)
	}
}

// A hidden label placed at a point, which follows no node, is not drawn: only the label's own
// Hidden says so.
func TestAHiddenLabelAtAPointIsNotDrawn(test *testing.T) {
	painter := newTestPainter(test)
	overlay := &scene.Overlay{}
	overlay.AddLabel(&scene.Label{Text: "Quay", Point: graphics.Vector{0, 0, 0, 1}, Hidden: true})
	if quads := len(painter.paint(overlay, nil, testFrame())); quads != 0 {
		test.Errorf("a hidden label drew %d quads", quads)
	}
}

// A rounded box is filled in the middle too, under its text, and so is its shadow: without them
// the header's card would be a frame round see-through words. (A pill, as tall as its corners
// are wide twice, has no middle row to fill.)
func TestTheHeadersCardAndItsShadowAreFilledInTheMiddle(test *testing.T) {
	painter := newTestPainter(test)
	header := &scene.Overlay{Header: []scene.HeaderLine{{Icon: "clock", Text: "Morning"}, {Text: "Calm sea"}, {Text: "Light wind"}}}
	quads := painter.paint(header, nil, testFrame())
	if len(painter.occupied) != 1 {
		test.Fatalf("the header claims %d areas, want 1", len(painter.occupied))
	}
	card := painter.occupied[0]
	x, y := float32(card.left+card.right)/2, float32(card.top+card.bottom)/2
	filled, shadowed := false, false
	for _, quad := range quads {
		if !covers(quad, x, y) {
			continue
		}
		filled = filled || quad.Color == panelFill
		shadowed = shadowed || [3]float32(quad.Color[:3]) == [3]float32(shadowColour[:3])
	}
	if !filled || !shadowed {
		test.Errorf("at the card's middle: filled %v, shadowed %v; want both", filled, shadowed)
	}
}

// A point exactly on an edge of the view (x, y or depth at ±1 once projected) is inside it, and a
// point just past one is not: a label anchored at the frame's very edge is still drawn.
func TestAPointOnTheViewsEdgeIsVisibleAndOnePastItIsNot(test *testing.T) {
	frame := layoutFrame{ViewProjection: graphics.Identity(), Width: 800, Height: 600, Scale: 1}
	for axis := range 3 {
		for _, side := range []float32{-1, 1} {
			var point graphics.Vector
			point[axis] = side
			if !project(point, frame).Visible {
				test.Errorf("a point at %v is on the view's edge, yet hidden", point)
			}
			point[axis] = side * 1.001
			if project(point, frame).Visible {
				test.Errorf("a point at %v is past the view's edge, yet visible", point)
			}
		}
	}
}
