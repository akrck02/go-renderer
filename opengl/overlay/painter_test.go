package overlay

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay/lucide"
	"github.com/akrck02/go-renderer/scene"
)

// smallDeviceSide is the largest texture of a made-up small GPU, small enough to fill in a test.
const smallDeviceSide = 256

// paintOnASmallDevice paints a list for a few frames with a painter kept within smallDeviceSide,
// and returns the painter and every warning it gave.
func paintOnASmallDevice(test *testing.T, list *draw2d.List, frames int) (*Painter, []string) {
	test.Helper()
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	var warnings []string
	painter.Warn = func(message string) { warnings = append(warnings, message) }
	painter.SetLargestTextureSide(smallDeviceSide)
	for range frames {
		painter.Paint(&scene.Overlay{Drawing: list}, nil, Frame{Width: 800, Height: 600})
	}
	return painter, warnings
}

// writeMoreThanTheSmallAtlasHolds writes sixty-two letters and digits at 96 pixels: far more
// glyphs than a 256-pixel atlas holds.
func writeMoreThanTheSmallAtlasHolds(list *draw2d.List) {
	list.Text("ABCDEFGHIJKLMNOPQRSTUVWXYZ", 0, 100, 96, draw2d.Bold, white)
	list.Text("abcdefghijklmnopqrstuvwxyz", 0, 200, 96, draw2d.Bold, white)
	list.Text("0123456789", 0, 300, 96, draw2d.Bold, white)
}

func TestTheAtlasNeverGrowsPastTheDevicesLargestTexture(test *testing.T) {
	var list draw2d.List
	writeMoreThanTheSmallAtlasHolds(&list)
	painter, _ := paintOnASmallDevice(test, &list, 1)
	if side := painter.Atlas().Size(); side > smallDeviceSide {
		test.Errorf("the atlas is %d pixels a side on a device that takes %d", side, smallDeviceSide)
	}
}

// Five pictures as large as the device's textures never ask for a larger image; one
// of them, with its border, still fits alone.
func TestThePicturesImageNeverGrowsPastTheDevicesLargestTexture(test *testing.T) {
	var list draw2d.List
	for number := range 5 {
		area := draw2d.Rectangle{X: float32(number * 100), Width: 100, Height: 100}
		list.Image(stripes(smallDeviceSide, smallDeviceSide), area, 0, white)
	}
	painter, _ := paintOnASmallDevice(test, &list, 1)
	if side := painter.Pictures().Size(); side == 0 || side > smallDeviceSide {
		test.Errorf("the pictures image is %d pixels a side on a device that takes %d", side, smallDeviceSide)
	}
	if len(painter.Pictures().entries) == 0 {
		test.Error("no picture fits, though one, shrunk to leave room for its border, would")
	}
}

func TestAFullAtlasIsReportedOnceWithItsCode(test *testing.T) {
	var list draw2d.List
	writeMoreThanTheSmallAtlasHolds(&list)
	_, warnings := paintOnASmallDevice(test, &list, 3)
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], atlasFull.Name()) {
		test.Fatalf("three frames past a full atlas warned %q; want one warning starting %s", warnings, atlasFull.Name())
	}
}

func TestAFullPicturesImageIsReportedOnceWithItsCode(test *testing.T) {
	var list draw2d.List
	for number := range 2 {
		list.Image(stripes(smallDeviceSide, smallDeviceSide), draw2d.Rectangle{X: float32(number * 100), Width: 100, Height: 100}, 0, white)
	}
	_, warnings := paintOnASmallDevice(test, &list, 3)
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], atlasFull.Name()) {
		test.Fatalf("two pictures that cannot share the image warned %q; want one %s", warnings, atlasFull.Name())
	}
}

func TestAnOverlayThatFitsWarnsNothing(test *testing.T) {
	var list draw2d.List
	list.Text("Harbour", 0, 20, 14, draw2d.Regular, white)
	list.Image(stripes(64, 64), draw2d.Rectangle{Width: 64, Height: 64}, 0, white)
	if _, warnings := paintOnASmallDevice(test, &list, 2); len(warnings) != 0 {
		test.Fatalf("a small overlay warned %q", warnings)
	}
}

// A negative side would make a rectangle that reads as a positive one turned around; it holds
// nothing, as 0 does, and the frame goes on with one warning.
func TestANegativeSideHoldsNothing(test *testing.T) {
	var list draw2d.List
	list.Text("Harbour", 0, 40, 20, draw2d.Regular, white)
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	var warnings []string
	painter.Warn = func(message string) { warnings = append(warnings, message) }
	painter.SetLargestTextureSide(-64)
	painter.Paint(&scene.Overlay{Drawing: &list}, nil, Frame{Width: 800, Height: 600})
	if side := painter.Atlas().Size(); side != 0 || len(warnings) != 1 {
		test.Errorf("a side of -64 gave an atlas of %d and warned %q", side, warnings)
	}
}

// A scene's labels follow their nodes every frame, so painting the scene again allocates nothing,
// and a node taken out of the scene since the last frame takes its label with it: the transforms
// kept from frame to frame are those of this frame only.
func TestPaintingASceneAgainAllocatesNothingAndForgetsRemovedNodes(test *testing.T) {
	painter := newTestPainter(test)
	boat := &scene.Node{Name: "boat"}
	world := scene.New()
	world.Nodes = []*scene.Node{boat}
	world.Overlay.AddLabel(&scene.Label{Node: boat, Text: "Boat"})
	frame := testFrame()
	paint := func() []Quad {
		return painter.PaintScene(world, frame.ViewProjection, frame.Width, frame.Height, frame.Scale)
	}
	paint()
	if allocations := testing.AllocsPerRun(10, func() { paint() }); allocations != 0 {
		test.Errorf("painting the scene again allocated %v times a frame", allocations)
	}
	world.Nodes = nil
	if quads := paint(); len(quads) != 0 {
		test.Errorf("the label of a node no longer in the scene drew %d quads, want none", len(quads))
	}
}

// textQuads is how many quads a frame draws from the atlas (text, not pictures or backdrops), and
// whether each reads inside it.
func textQuads(test *testing.T, painter *Painter, list *draw2d.List) int {
	test.Helper()
	quads := painter.Paint(&scene.Overlay{Drawing: list}, nil, Frame{Width: 800, Height: 600})
	count := 0
	side := float32(painter.Atlas().Size())
	for _, quad := range quads {
		if quad.Pictured || quad.Backdrop {
			continue
		}
		count++
		for _, coordinate := range quad.Atlas {
			if coordinate < 0 || coordinate > side {
				test.Errorf("a quad reads the atlas at %v, outside its %v pixels", quad.Atlas, side)
				return count
			}
		}
	}
	return count
}

// The setter called after glyphs are in a larger atlas starts it again within the side, and the
// next frame draws the same text from it.
func TestTextDrawnBeforeTheLimitIsDrawnAgainWithinIt(test *testing.T) {
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	painter.Warn = func(string) {}
	var list draw2d.List
	list.Text("Harbour", 0, 40, 20, draw2d.Regular, white)
	before := textQuads(test, painter, &list)
	version := painter.Atlas().Version
	painter.SetLargestTextureSide(256)
	after := textQuads(test, painter, &list)
	if painter.Atlas().Size() > 256 || painter.Atlas().Version == version {
		test.Errorf("the atlas is %d a side, version %d (was %d)", painter.Atlas().Size(), painter.Atlas().Version, version)
	}
	if after != before {
		test.Errorf("the text drew %d quads before the limit and %d after", before, after)
	}
}

// A side smaller than one glyph or one picture draws neither, says so once, and goes on.
func TestASideSmallerThanAGlyphOrAPictureWarnsOnceAndGoesOn(test *testing.T) {
	for _, side := range []int{1, 2, 8} {
		painter, err := NewPainter(Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		var warnings []string
		painter.Warn = func(message string) { warnings = append(warnings, message) }
		painter.SetLargestTextureSide(side)
		var list draw2d.List
		list.Text("Harbour", 0, 40, 20, draw2d.Regular, white)
		list.Image(stripes(32, 32), draw2d.Rectangle{X: 100, Width: 32, Height: 32}, 0, white)
		for range 3 {
			painter.Paint(&scene.Overlay{Drawing: &list}, nil, Frame{Width: 800, Height: 600})
		}
		if painter.Atlas().Size() > side || painter.Pictures().Size() > side || len(warnings) != 1 {
			test.Errorf("side %d: atlas %d, pictures %d, warned %q", side, painter.Atlas().Size(), painter.Pictures().Size(), warnings)
		}
	}
}

// A device that answers no largest side at all (Limits' zero value) must not stop the program.
func TestASideOfZeroDoesNotHangThePainter(test *testing.T) {
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	painter.Warn = func(string) {}
	painter.SetLargestTextureSide(0)
	var list draw2d.List
	list.Text("Harbour", 0, 40, 20, draw2d.Regular, white)
	done := make(chan bool)
	go func() {
		painter.Paint(&scene.Overlay{Drawing: &list}, nil, Frame{Width: 800, Height: 600})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		test.Fatal("a frame with a largest side of 0 never ended")
	}
}

// Titles in several faces and sizes, and body text, on a 2,048 device all draw every character
// they would draw on an unlimited one, warning nothing: each size draws only the characters it
// writes, so a 200-pixel title fits beside the others.
func TestTitlesInSeveralFacesAndSizesAreDrawnWhole(test *testing.T) {
	var list draw2d.List
	list.Text("Café 10 €", 0, 220, 200, draw2d.Regular, white)
	list.Text("Zürich → Köln", 0, 400, 150, draw2d.Bold, white)
	list.Text("Ærøskøbing", 0, 520, 100, draw2d.Medium, white)
	list.Text("½ · ¾ · ±", 0, 600, 80, draw2d.Mono, white)
	list.Text("The harbour opens at nine.", 0, 640, 18, draw2d.Regular, white)
	unlimited, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	want := textQuads(test, unlimited, &list)
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	var warnings []string
	painter.Warn = func(message string) { warnings = append(warnings, message) }
	painter.SetLargestTextureSide(2048)
	for frame := range 2 {
		if drawn := textQuads(test, painter, &list); drawn != want || len(warnings) != 0 {
			test.Fatalf("frame %d drew %d quads on a 2,048 atlas, %d without a limit; warned %q", frame, drawn, want, warnings)
		}
	}
}

func TestIconsAreFoundByName(test *testing.T) {
	for _, name := range []string{"anchor", "sailboat", "lighthouse", "clock", "triangle-alert"} {
		if _, found := lucide.Codepoint(name); !found {
			test.Fatalf("no icon %q", name)
		}
	}
	painter := newTestPainter(test)
	character, _ := painter.findIcon("anchor")
	if entry := painter.atlas.glyph(painter.fonts, iconFace, 16, character); entry.Bounds.Empty() {
		test.Fatalf("the anchor icon should draw something")
	}
}

func TestUnknownIconsWarnOnceAndDrawNothing(test *testing.T) {
	painter := newTestPainter(test)
	var warnings []string
	painter.Warn = func(message string) { warnings = append(warnings, message) }
	overlay := &scene.Overlay{}
	overlay.AddLabel(&scene.Label{Icon: "sea-serpent", Point: graphics.Vector{0, 0, 0, 1}})
	frame := testFrame()
	for range 3 {
		if quads := painter.Paint(overlay, nil, frame); len(quads) != 0 {
			test.Fatalf("an unknown icon alone draws nothing, got %d quads", len(quads))
		}
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "sea-serpent") {
		test.Fatalf("expected one warning, got %v", warnings)
	}
}

func TestWithoutWarnAProblemGoesToTheDefaultLogger(test *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(previous)
	painter := newTestPainter(test)
	painter.Report("the lights are off")
	if !strings.Contains(logged.String(), "level=WARN") || !strings.Contains(logged.String(), "the lights are off") {
		test.Fatalf("logged %q", logged.String())
	}
}

func TestASceneLabelFollowsItsNode(test *testing.T) {
	painter := newTestPainter(test)
	boat := &scene.Node{Name: "boat"}
	world := scene.New()
	world.Nodes = []*scene.Node{boat}
	world.Overlay.AddLabel(&scene.Label{Node: boat, Text: "Boat"})
	frame := testFrame()
	still := boundsOf(painter.PaintScene(world, frame.ViewProjection, frame.Width, frame.Height, frame.Scale))
	boat.Transform = graphics.Translate(graphics.Vector{1, 0, 0, 0})
	moved := boundsOf(painter.PaintScene(world, frame.ViewProjection, frame.Width, frame.Height, frame.Scale))
	if moved[0] <= still[0]+10 {
		test.Fatalf("the label moves right with its node: from %v to %v", still, moved)
	}
}

func TestOnlyTheNodesOfShownLabelsAreFollowed(test *testing.T) {
	painter := newTestPainter(test)
	boat, quay := &scene.Node{Name: "boat"}, &scene.Node{Name: "quay"}
	world := scene.New()
	world.Nodes = []*scene.Node{boat, quay}
	world.Overlay.AddLabel(&scene.Label{Node: boat, Text: "Boat"})
	world.Overlay.AddLabel(&scene.Label{Node: quay, Text: "Quay", Hidden: true})
	frame := testFrame()
	painter.PaintScene(world, frame.ViewProjection, frame.Width, frame.Height, frame.Scale)
	if len(painter.anchored) != 1 || !painter.anchored[boat] {
		test.Fatalf("followed %v, want only the boat: a hidden label's node costs nothing", painter.anchored)
	}
	world.Overlay.Labels = nil
	painter.PaintScene(world, frame.ViewProjection, frame.Width, frame.Height, frame.Scale)
	if len(painter.anchored) != 0 {
		test.Fatalf("followed %v after the labels went, want none", painter.anchored)
	}
}

// paintedIcon paints one label with an icon, with the Go Regular and an icon font of the
// overlay's files, and returns how many quads it drew and the warnings it gave.
func paintedIcon(test *testing.T, iconFont, icon string) (quads int, warnings []string) {
	test.Helper()
	painter, err := NewPainter(Fonts{Regular: readFontFile(test, "smallfonts/Go-Regular.ttf"), Icons: readFontFile(test, iconFont)})
	if err != nil {
		test.Fatal(err)
	}
	painter.Warn = func(message string) { warnings = append(warnings, message) }
	overlay := &scene.Overlay{}
	overlay.AddLabel(&scene.Label{Icon: icon, Point: graphics.Vector{0, 0, 0, 1}})
	return len(painter.Paint(overlay, nil, testFrame())), warnings
}

// An icon the given font lacks draws nothing, as an unknown name does, and so it is reported once,
// as an unknown name is: a program that gave a part of Lucide learns which icon it left out.
func TestAnIconTheGivenFontLacksIsReported(test *testing.T) {
	if _, warnings := paintedIcon(test, "lucide/lucide-small.ttf", "ship"); len(warnings) != 1 {
		test.Errorf("an icon the given font lacks gave the warnings %q, want one", warnings)
	}
}

// paintSceneQuads paints a scene's overlay on the test frame and counts its quads.
func paintSceneQuads(painter *Painter, world *scene.Scene) int {
	frame := testFrame()
	return len(painter.PaintScene(world, frame.ViewProjection, frame.Width, frame.Height, frame.Scale))
}

func TestALabelIsNotDrawnOnceItsNodeLeavesTheSceneOrHides(test *testing.T) {
	painter := newTestPainter(test)
	boat := &scene.Node{Name: "boat"}
	harbour := &scene.Node{Name: "harbour", Children: []*scene.Node{boat}}
	world := scene.New()
	world.Nodes = []*scene.Node{harbour}
	world.Overlay.AddLabel(&scene.Label{Node: boat, Text: "Boat"})
	if paintSceneQuads(painter, world) == 0 {
		test.Fatal("the boat's label is not drawn")
	}
	harbour.Hidden = true
	if count := paintSceneQuads(painter, world); count != 0 {
		test.Errorf("a label under a hidden node drew %d quads", count)
	}
	harbour.Hidden, harbour.Children = false, nil
	if count := paintSceneQuads(painter, world); count != 0 {
		test.Errorf("a label of a node taken out of the scene drew %d quads", count)
	}
}

func TestAPainterMovedToAnotherSceneFollowsOnlyItsNodes(test *testing.T) {
	painter := newTestPainter(test)
	boat := &scene.Node{Name: "boat"}
	first := scene.New()
	first.Nodes = []*scene.Node{boat}
	first.Overlay.AddLabel(&scene.Label{Node: boat, Text: "Boat"})
	second := scene.New()
	second.Overlay.AddLabel(&scene.Label{Node: boat, Text: "Boat"}) // the same node, not in this scene
	paintSceneQuads(painter, first)
	if count := paintSceneQuads(painter, second); count != 0 {
		test.Errorf("a label of a node of the previous scene drew %d quads", count)
	}
	if paintSceneQuads(painter, first) == 0 {
		test.Error("back on the first scene, the boat's label is not drawn")
	}
}
