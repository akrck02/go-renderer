package overlay

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/scene"
)

func TestPlainRectangleFillsItsArea(test *testing.T) {
	var list draw2d.List
	list.Rectangle(draw2d.Rectangle{X: 10, Y: 20, Width: 100, Height: 30}, 0, white, draw2d.Transparent, 0)
	quads := paintList(test, &list, 2)
	if bounds := covered(quads); bounds != [4]float32{20, 40, 220, 100} {
		test.Fatalf("the rectangle covers its area at twice the density, got %v", bounds)
	}
}

func TestARoundedRectangleHasItsBorderInside(test *testing.T) {
	var list draw2d.List
	list.Rectangle(draw2d.Rectangle{X: 0, Y: 0, Width: 80, Height: 28}, 6, white, draw2d.MustHex("#dde3ea"), 1)
	quads := paintList(test, &list, 1)
	if len(quads) != 9+8 {
		test.Fatalf("a fill is nine patches and a border eight, got %d quads", len(quads))
	}
	if bounds := covered(quads); bounds != [4]float32{0, 0, 80, 28} {
		test.Fatalf("got %v", bounds)
	}
}

func TestHigherLayersAreDrawnLater(test *testing.T) {
	var list draw2d.List
	list.SetLayer(1)
	list.Rectangle(draw2d.Rectangle{X: 0, Y: 0, Width: 10, Height: 10}, 0, draw2d.MustHex("#ff0000"), draw2d.Transparent, 0)
	list.SetLayer(0)
	list.Rectangle(draw2d.Rectangle{X: 0, Y: 0, Width: 10, Height: 10}, 0, draw2d.MustHex("#0000ff"), draw2d.Transparent, 0)
	quads := paintList(test, &list, 1)
	if last := quads[len(quads)-1]; last.Color[0] != 1 {
		test.Fatalf("the red rectangle is on the higher layer, so it is drawn last: %v", last.Color)
	}
}

func TestIconsAreDrawnByName(test *testing.T) {
	var list draw2d.List
	list.Icon("anchor", 10, 10, 16, white)
	quads := paintList(test, &list, 1)
	if len(quads) != 1 {
		test.Fatalf("an icon is one glyph, got %d quads", len(quads))
	}
	bounds := covered(quads)
	if bounds[0] < 10 || bounds[1] < 10 || bounds[2] > 26 || bounds[3] > 26 {
		test.Fatalf("the icon stays inside its square: %v", bounds)
	}
}

// paintWithSnapshots paints a list and gives its quads and the snapshots the backend must take.
func paintWithSnapshots(test *testing.T, list *draw2d.List, scale float32) ([]Quad, []Snapshot) {
	test.Helper()
	painter := newTestPainter(test)
	quads := painter.paint(&scene.Overlay{Drawing: list}, nil, layoutFrame{Width: 800, Height: 600, Scale: scale})
	return quads, painter.Snapshots()
}

func TestAListWithoutBackdropsAsksForNoSnapshot(test *testing.T) {
	var list draw2d.List
	list.Rectangle(draw2d.Rectangle{X: 10, Y: 10, Width: 100, Height: 50}, 8, white, draw2d.Transparent, 0)
	quads, snapshots := paintWithSnapshots(test, &list, 1)
	if len(snapshots) != 0 {
		test.Fatalf("nothing frosted, no snapshot: got %v", snapshots)
	}
	for _, quad := range quads {
		if quad.Backdrop {
			test.Fatal("no quad reads a backdrop")
		}
	}
}

func TestABackdropIsARoundedFillThatReadsTheSnapshot(test *testing.T) {
	var list draw2d.List
	area := draw2d.Rectangle{X: 20, Y: 30, Width: 200, Height: 100}
	list.Backdrop(area, 12, 24)
	quads, snapshots := paintWithSnapshots(test, &list, 1)
	if len(quads) == 0 {
		test.Fatal("a backdrop is laid out")
	}
	for _, quad := range quads {
		if !quad.Backdrop {
			test.Fatal("every quad of a backdrop reads the snapshot")
		}
	}
	if bounds := covered(quads); bounds != [4]float32{20, 30, 220, 130} {
		test.Fatalf("a backdrop covers its area, got %v", bounds)
	}
	if len(snapshots) != 1 || snapshots[0].At != 0 || snapshots[0].Blur != 24 {
		test.Fatalf("one snapshot, taken before it, with its blur: got %v", snapshots)
	}
}

func TestTheBackdropsOfALayerShareOneSnapshotTakenBeforeTheFirst(test *testing.T) {
	var list draw2d.List
	list.Rectangle(draw2d.Rectangle{X: 0, Y: 0, Width: 800, Height: 600}, 0, white, draw2d.Transparent, 0)
	for row := float32(0); row < 3; row++ {
		panel := draw2d.Rectangle{X: 20, Y: 20 + row*120, Width: 300, Height: 100}
		list.Backdrop(panel, 12, 16+row*4)
		list.Rectangle(panel, 12, draw2d.MustHex("#ffffff20"), draw2d.Transparent, 0)
	}
	quads, snapshots := paintWithSnapshots(test, &list, 2)
	if len(snapshots) != 1 {
		test.Fatalf("three panels of one layer cost one snapshot, got %d", len(snapshots))
	}
	if !quads[snapshots[0].At].Backdrop || quads[snapshots[0].At-1].Backdrop {
		test.Fatal("the snapshot is taken after the ground and just before the first backdrop")
	}
	if snapshots[0].Blur != 24*2 {
		test.Fatalf("the snapshot takes the widest blur of its layer, in screen pixels: got %v", snapshots[0].Blur)
	}
}

func TestEachLayerWithBackdropsTakesItsOwnSnapshot(test *testing.T) {
	var list draw2d.List
	list.Backdrop(draw2d.Rectangle{X: 10, Y: 10, Width: 100, Height: 100}, 8, 24)
	list.SetLayer(1) // a dialog over the page: its glass blurs the page, panels included
	list.Backdrop(draw2d.Rectangle{X: 50, Y: 50, Width: 100, Height: 100}, 8, 24)
	_, snapshots := paintWithSnapshots(test, &list, 1)
	if len(snapshots) != 2 || snapshots[1].At <= snapshots[0].At {
		test.Fatalf("a layer over another takes a snapshot of its own, later: got %v", snapshots)
	}
}

// paintWithLights lays out a list at a scale and gives its quads, lights and lightings.
func paintWithLights(test *testing.T, list *draw2d.List, scale float32) ([]Quad, []LightQuad, []Lighting) {
	test.Helper()
	painter := newTestPainter(test)
	quads := painter.paint(&scene.Overlay{Drawing: list}, nil, layoutFrame{Width: 800, Height: 600, Scale: scale})
	return quads, painter.Lights(), painter.Lightings()
}

func TestAPointLightIsASquareRoundItsCentre(test *testing.T) {
	var list draw2d.List
	list.PointLight(100, 50, 10, 40, draw2d.Color{1, 0.9, 0.6, 1.5})
	list.Lighting(draw2d.Color{1, 1, 1, 0.72})
	_, lights, lightings := paintWithLights(test, &list, 2)
	if len(lights) != 1 || lights[0].Screen != [4]float32{120, 20, 280, 180} || lights[0].Inner != 0.25 || lights[0].Pictured {
		test.Fatalf("the light, at twice the scale, is %+v", lights)
	}
	if lights[0].Color != [4]float32{1, 0.9, 0.6, 1.5} {
		test.Fatalf("the light's colour is %v", lights[0].Color)
	}
	if len(lightings) != 1 || lightings[0] != (Lighting{At: 0, First: 0, Last: 1, Ambient: [4]float32{1, 1, 1, 0.72}, Area: [4]float32{0, 0, 800, 600}}) {
		test.Fatalf("the lighting is %+v", lightings)
	}
}

func TestALightingLightsWhatWasDrawnBeforeItWithTheLightsSinceTheLast(test *testing.T) {
	var list draw2d.List
	list.Rectangle(draw2d.Rectangle{Width: 800, Height: 600}, 0, white, draw2d.Transparent, 0)
	list.PointLight(100, 100, 0, 50, white)
	list.PointLight(300, 100, 0, 50, white)
	list.Lighting(draw2d.Color{0, 0, 0, 1})
	list.SetLayer(1)
	list.PointLight(500, 100, 0, 50, white)
	list.Lighting(draw2d.Color{0, 0, 0, 1})
	list.Rectangle(draw2d.Rectangle{X: 10, Y: 10, Width: 50, Height: 20}, 0, white, draw2d.Transparent, 0)
	quads, lights, lightings := paintWithLights(test, &list, 1)
	if len(lights) != 3 || len(lightings) != 2 {
		test.Fatalf("three lights and two lightings became %d and %d", len(lights), len(lightings))
	}
	first, second := lightings[0], lightings[1]
	if first.First != 0 || first.Last != 2 || second.First != 2 || second.Last != 3 {
		test.Fatalf("the lightings take the lights %v and %v", first, second)
	}
	if first.At == 0 || second.At != first.At || second.At >= len(quads) {
		test.Fatalf("the lightings come after the background (%d), and before the rectangle above them: %d of %d", first.At, second.At, len(quads))
	}
}

func TestASpriteLightShinesThroughItsPicture(test *testing.T) {
	pixels := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for x := range 4 {
		pixels.Set(x, 1, color.NRGBA{255, 255, 255, 255})
	}
	picture := draw2d.NewImage(pixels)
	var list draw2d.List
	list.SpriteLight(picture, draw2d.Rectangle{X: 10, Y: 10, Width: 40, Height: 40}, draw2d.Color{1, 1, 0.8, 1})
	list.Lighting(draw2d.Color{1, 1, 1, 0.5})
	_, lights, _ := paintWithLights(test, &list, 1)
	if len(lights) != 1 || !lights[0].Pictured || lights[0].Picture[2]-lights[0].Picture[0] != 4 {
		test.Fatalf("the sprite light is %+v", lights)
	}
}

func TestNothingLitCostsNothing(test *testing.T) {
	var list draw2d.List
	list.Rectangle(draw2d.Rectangle{Width: 100, Height: 100}, 0, white, draw2d.Transparent, 0)
	_, lights, lightings := paintWithLights(test, &list, 1)
	if len(lights) != 0 || len(lightings) != 0 {
		test.Fatalf("an unlit list has %d lights and %d lightings", len(lights), len(lightings))
	}
}

func TestALightingLightsItsClipOrTheWholeFrame(test *testing.T) {
	var list draw2d.List
	list.Lighting(draw2d.Color{1, 1, 1, 1})
	list.PushClip(draw2d.Rectangle{X: 100, Y: 50, Width: 200, Height: 100})
	list.Lighting(draw2d.Color{1, 1, 1, 1})
	list.PopClip()
	_, _, lightings := paintWithLights(test, &list, 2)
	if whole := lightings[0].Area; whole != [4]float32{0, 0, 800, 600} {
		test.Errorf("a lighting with no clip lights %v, not the whole frame", whole)
	}
	if clipped := lightings[1].Area; clipped != [4]float32{200, 100, 600, 300} {
		test.Errorf("a lighting under a clip lights %v, not the clip in screen pixels", clipped)
	}
}

// draw2d promises that a command drawn inside a clip draws nothing outside it (Command.Clip). The
// painter cuts every quad to its command's clip, but the lights went to their own list, each with
// its whole square, and the Lighting lights its own clip or the whole frame: a lamp in a scrolled
// panel shone over the interface around the panel. A light keeps its whole
// square, so its disc keeps its shape, and what is drawn of it lies inside its clip.
func TestALightAddedInsideAClipShinesOnlyInsideIt(test *testing.T) {
	var list draw2d.List
	panel := draw2d.Rectangle{X: 100, Y: 100, Width: 50, Height: 50}
	list.PushClip(panel)
	list.PointLight(125, 140, 10, 100, draw2d.Color{1, 1, 1, 1})
	list.PopClip()
	list.Lighting(draw2d.Color{1, 1, 1, 0.5})
	_, lights, lightings := paintWithLights(test, &list, 1)
	if len(lights) != 1 || len(lightings) != 1 {
		test.Fatalf("one light and one lighting became %d and %d", len(lights), len(lightings))
	}
	clip := [4]float32{panel.X, panel.Y, panel.Right(), panel.Bottom()}
	vertices := AppendLightVertices(nil, lights)
	for corner := 0; corner < len(vertices); corner += FloatsPerVertex {
		x, y := vertices[corner], vertices[corner+1]
		if !within([4]float32{x, y, x, y}, clip) {
			test.Errorf("the light is drawn at (%v, %v), past its clip %v", x, y, clip)
		}
	}
	// the light's centre, 125 across and 40 above the clip's bottom, stays at the disc's middle
	if left, right := vertices[LightCornerDisc], vertices[LightCornerDisc+2*FloatsPerVertex]; left != -0.25 || right != 0.25 {
		test.Errorf("the disc's coordinates across the clip are %v to %v, want -0.25 to 0.25: the disc is squeezed", left, right)
	}
}

// within tells whether a rectangle on screen (left, top, right, bottom) lies inside another.
func within(area, outer [4]float32) bool {
	return area[0] >= outer[0] && area[1] >= outer[1] && area[2] <= outer[2] && area[3] <= outer[3]
}

func TestAShapesQuadsCarryItsColours(test *testing.T) {
	fill, border := draw2d.MustHex("#336699"), draw2d.MustHex("#cc0000")
	var list draw2d.List
	list.Rectangle(draw2d.Rectangle{Width: 80, Height: 28}, 6, fill, border, 1)
	colours := map[[4]float32]int{}
	for _, quad := range paintList(test, &list, 1) {
		colours[quad.Color]++
	}
	if len(colours) != 2 || colours[[4]float32(fill)] != 9 || colours[[4]float32(border)] != 8 {
		test.Fatalf("got colours %v; want nine fill patches and eight border pieces", colours)
	}
}

func TestQuadsComeInTheListsOrderWithinALayer(test *testing.T) {
	first, second := draw2d.MustHex("#111111"), draw2d.MustHex("#222222")
	var list draw2d.List
	list.Rectangle(draw2d.Rectangle{Width: 10, Height: 10}, 0, first, draw2d.Transparent, 0)
	list.Rectangle(draw2d.Rectangle{X: 5, Width: 10, Height: 10}, 0, second, draw2d.Transparent, 0)
	quads := paintList(test, &list, 1)
	if len(quads) != 2 || quads[0].Color != [4]float32(first) || quads[1].Color != [4]float32(second) {
		test.Fatalf("got %+v; want the first rectangle, then the second over it", quads)
	}
}

func TestEachFrostedFrameTakesItsOwnSnapshot(test *testing.T) {
	painter := newTestPainter(test)
	var list draw2d.List
	list.Backdrop(draw2d.Rectangle{Width: 100, Height: 100}, 8, 12)
	list.Backdrop(draw2d.Rectangle{X: 200, Width: 100, Height: 100}, 8, 4)
	for frame := range 2 {
		paintFrame(painter, &list)
		if snapshots := painter.Snapshots(); len(snapshots) != 1 || snapshots[0].At != 0 || snapshots[0].Blur != 12 {
			test.Fatalf("frame %d asks for %+v; want one snapshot before the first quad, at the widest blur", frame, snapshots)
		}
	}
}

// BenchmarkSortingCommandsByLayer is the stable sort by layer done every frame (listPainter.drawingOrder).
func BenchmarkSortingCommandsByLayer(benchmark *testing.B) {
	var list draw2d.List
	busyEditorList(&list, 8, 100)
	painter := newTestPainter(benchmark)
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for range benchmark.N {
		painter.drawingOrder(&list)
	}
}

// BenchmarkSortingAnApplicationFrameByLayer is the per-frame stable sort of the commands by layer, even
// when every command is already in layer order.
func BenchmarkSortingAnApplicationFrameByLayer(benchmark *testing.B) {
	for _, hiddenRows := range []int{0, 1000} {
		benchmark.Run(fmt.Sprintf("hiddenRows=%d", hiddenRows), func(benchmark *testing.B) {
			painter := newTestPainter(benchmark)
			list := applicationList(hiddenRows)
			benchmark.ReportAllocs()
			benchmark.ResetTimer()
			for range benchmark.N {
				painter.drawingOrder(list)
			}
		})
	}
}

func TestLightsLightingsAndSnapshotsLastOnlyTheirFrame(test *testing.T) {
	painter := newTestPainter(test)
	var lit draw2d.List
	lit.Backdrop(draw2d.Rectangle{Width: 100, Height: 100}, 8, 12)
	lit.PointLight(50, 50, 10, 40, white)
	lit.Lighting(draw2d.Color{0.2, 0.2, 0.2, 1})
	paintFrame(painter, &lit)
	if len(painter.Lights()) == 0 || len(painter.Lightings()) == 0 || len(painter.Snapshots()) == 0 {
		test.Fatal("the lit, frosted frame asks for no light or snapshot")
	}
	var plain draw2d.List
	plain.Rectangle(draw2d.Rectangle{Width: 100, Height: 100}, 0, white, draw2d.Transparent, 0)
	paintFrame(painter, &plain)
	if len(painter.Lights()) != 0 || len(painter.Lightings()) != 0 || len(painter.Snapshots()) != 0 {
		test.Fatalf("a plain frame after a lit one keeps %d lights, %d lightings, %d snapshots",
			len(painter.Lights()), len(painter.Lightings()), len(painter.Snapshots()))
	}
}

// A draw list's unknown icon is reported as a label's is, once however many frames draw it, and
// the frames after the first allocate nothing for it: the list painter only notes it, and the
// Painter, which holds Warn, tells the program.
func TestAnUnknownIconInADrawListWarnsOnce(test *testing.T) {
	painter := newTestPainter(test)
	var warnings []error
	painter.Warn = func(problem error) { warnings = append(warnings, problem) }
	var list draw2d.List
	list.Icon("sea-serpent", 10, 10, 16, draw2d.Color{1, 1, 1, 1})
	overlay := &scene.Overlay{Drawing: &list}
	frame := testFrame()
	painter.paint(overlay, nil, frame)
	if allocations := framesAllocations(func() { painter.paint(overlay, nil, frame) }); allocations != 0 {
		test.Errorf("painting the unknown icon %d times again allocates %v times", framesCounted, allocations)
	}
	if len(warnings) != 1 || !failure.Is(warnings[0], IconUnknown) || !strings.Contains(warnings[0].Error(), "sea-serpent") {
		test.Errorf("expected one warning, got %v", warnings)
	}
}

// A list whose layers come out of order (a dialog added before the panel under it) is sorted
// every frame, and sorting it allocates nothing: under TinyGo, on the 3DS, a closure capturing
// the list would be made on the heap at every frame.
func TestSortingALayeredListAgainAllocatesNothing(test *testing.T) {
	painter := newTestPainter(test)
	var list draw2d.List
	list.SetLayer(1)
	list.Rectangle(draw2d.Rectangle{X: 20, Y: 20, Width: 100, Height: 60}, 8, draw2d.Color{1, 1, 1, 1}, draw2d.Transparent, 0)
	list.SetLayer(0)
	list.Rectangle(draw2d.Rectangle{Width: 200, Height: 100}, 0, draw2d.Color{0, 0, 0, 1}, draw2d.Transparent, 0)
	overlay := &scene.Overlay{Drawing: &list}
	painter.paint(overlay, nil, testFrame())
	if allocations := framesAllocations(func() { painter.paint(overlay, nil, testFrame()) }); allocations != 0 {
		test.Errorf("painting a list whose layers are out of order %d times allocated %v times", framesCounted, allocations)
	}
}

// Snapshots promise to cost nothing when nothing on screen is frosted. A backdrop scrolled out of
// the frame (a panel further down a list), or one less than a pixel across, frosts nothing, so it
// asks the backend for no picture of the whole frame to take and blur.
func TestABackdropThatCoversNothingOnScreenAsksForNoSnapshot(test *testing.T) {
	for _, area := range []draw2d.Rectangle{{X: 2000, Y: 3000, Width: 50, Height: 100}, {X: 20, Y: 30, Width: 0.2, Height: 100}} {
		var list draw2d.List
		list.Backdrop(area, 12, 24)
		if _, snapshots := paintWithSnapshots(test, &list, 1); len(snapshots) != 0 {
			test.Errorf("a backdrop at %v frosts nothing on screen, so no snapshot: got %v", area, snapshots)
		}
	}
}

// A backdrop or rectangle with no width or no height on screen covers nothing.
func TestAShapeWithNoWidthOrNoHeightDrawsNothing(test *testing.T) {
	for _, area := range []draw2d.Rectangle{{X: 20, Y: 30, Width: 0.2, Height: 100}, {X: 20, Y: 30, Width: 100, Height: 0.2}} {
		var list draw2d.List
		list.Backdrop(area, 12, 24)
		list.Rectangle(area, 4, white, white, 2)
		if quads, _ := paintWithSnapshots(test, &list, 1); len(quads) != 0 {
			test.Errorf("%v is less than a pixel across, yet made %d quads", area, len(quads))
		}
	}
}

// covers tells whether a quad covers a point on screen.
func covers(quad Quad, x, y float32) bool {
	return quad.Screen[0] <= x && x < quad.Screen[2] && quad.Screen[1] <= y && y < quad.Screen[3]
}

// A square border is its width all round, inside its area: its edges cover the ring once each,
// with no gap and no corner drawn twice (which a translucent border would show darker), and leave
// the middle empty.
func TestASquareBorderCoversItsRingOnceAndLeavesTheMiddle(test *testing.T) {
	var list draw2d.List
	list.Rectangle(draw2d.Rectangle{X: 10, Y: 10, Width: 40, Height: 30}, 0, draw2d.Transparent, white, 2)
	quads, _ := paintWithSnapshots(test, &list, 1)
	covered := float32(0)
	for _, quad := range quads {
		if quad.Screen[0] < 10 || quad.Screen[1] < 10 || quad.Screen[2] > 50 || quad.Screen[3] > 40 {
			test.Errorf("an edge at %v leaves the border's area", quad.Screen)
		}
		if covers(quad, 30, 25) {
			test.Errorf("an edge at %v covers the middle", quad.Screen)
		}
		covered += (quad.Screen[2] - quad.Screen[0]) * (quad.Screen[3] - quad.Screen[1])
	}
	if ring := float32(40*30 - 36*26); covered != ring {
		test.Errorf("the edges cover %v pixels, want the ring's %v", covered, ring)
	}
}

// A shadow is soft only at its edges: its middle is filled too, or a panel over a translucent
// shadow would show a hole.
func TestAShadowFillsItsMiddle(test *testing.T) {
	var list draw2d.List
	list.Shadow(draw2d.Rectangle{X: 100, Y: 100, Width: 100, Height: 100}, 8, 6, 0, draw2d.Color{0, 0, 0, 0.5})
	quads, _ := paintWithSnapshots(test, &list, 1)
	for _, quad := range quads {
		if covers(quad, 150, 150) {
			return
		}
	}
	test.Errorf("no quad of the shadow's %d covers its middle", len(quads))
}
