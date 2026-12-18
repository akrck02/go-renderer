package overlay

import (
	"bytes"
	"fmt"
	"hash/maphash"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/overlay/lucide"
	"github.com/akrck02/go-renderer/scene"
)

// smallDeviceSide is the largest texture of a made-up small GPU, small enough to fill in a test.
const smallDeviceSide = 256

// paintOnASmallDevice paints a list for a few frames with a painter kept within smallDeviceSide,
// and returns the painter and every warning it gave.
func paintOnASmallDevice(test *testing.T, list *draw2d.List, frames int) (*Painter, []error) {
	test.Helper()
	painter := newTestPainter(test)
	var warnings []error
	painter.Warn = func(problem error) { warnings = append(warnings, problem) }
	painter.SetLargestTextureSide(smallDeviceSide)
	for range frames {
		painter.paint(&scene.Overlay{Drawing: list}, nil, layoutFrame{Width: 800, Height: 600})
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
	if len(warnings) != 1 || !failure.Is(warnings[0], AtlasFull) {
		test.Fatalf("three frames past a full atlas warned %q; want one warning starting %s", warnings, AtlasFull.Name())
	}
}

// A glyph too large to draw is a broken font's, the same every frame: told once, with its code.
func TestAGlyphTooLargeIsReportedOnceWithItsCode(test *testing.T) {
	huge := hugeGlyphFont(test)
	painter, err := NewPainter(withBuiltInFonts(test, Fonts{Regular: huge, Medium: huge, Bold: huge, Folders: []string{}}))
	if err != nil {
		test.Fatal(err)
	}
	var warnings []error
	painter.Warn = func(problem error) { warnings = append(warnings, problem) }
	var list draw2d.List
	list.Text("a", 0, 100, 16, draw2d.Regular, white)
	for range 3 {
		painter.paint(&scene.Overlay{Drawing: &list}, nil, layoutFrame{Width: 800, Height: 600})
	}
	if len(warnings) != 1 || !failure.Is(warnings[0], GlyphTooLarge) {
		test.Fatalf("three frames with the huge a warned %q; want one warning starting %s", warnings, GlyphTooLarge.Name())
	}
}

func TestAFullPicturesImageIsReportedOnceWithItsCode(test *testing.T) {
	var list draw2d.List
	for number := range 2 {
		list.Image(stripes(smallDeviceSide, smallDeviceSide), draw2d.Rectangle{X: float32(number * 100), Width: 100, Height: 100}, 0, white)
	}
	_, warnings := paintOnASmallDevice(test, &list, 3)
	if len(warnings) != 1 || !failure.Is(warnings[0], AtlasFull) {
		test.Fatalf("two pictures that cannot share the image warned %q; want one %s", warnings, AtlasFull.Name())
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
	painter := newTestPainter(test)
	var warnings []error
	painter.Warn = func(problem error) { warnings = append(warnings, problem) }
	painter.SetLargestTextureSide(-64)
	painter.paint(&scene.Overlay{Drawing: &list}, nil, layoutFrame{Width: 800, Height: 600})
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
	if allocations := framesAllocations(func() { paint() }); allocations != 0 {
		test.Errorf("painting the scene %d times again allocated %v times", framesCounted, allocations)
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
	quads := painter.paint(&scene.Overlay{Drawing: list}, nil, layoutFrame{Width: 800, Height: 600})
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
	painter := newTestPainter(test)
	painter.Warn = func(error) {}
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
		painter := newTestPainter(test)
		var warnings []error
		painter.Warn = func(problem error) { warnings = append(warnings, problem) }
		painter.SetLargestTextureSide(side)
		var list draw2d.List
		list.Text("Harbour", 0, 40, 20, draw2d.Regular, white)
		list.Image(stripes(32, 32), draw2d.Rectangle{X: 100, Width: 32, Height: 32}, 0, white)
		for range 3 {
			painter.paint(&scene.Overlay{Drawing: &list}, nil, layoutFrame{Width: 800, Height: 600})
		}
		if painter.Atlas().Size() > side || painter.Pictures().Size() > side || len(warnings) != 1 {
			test.Errorf("side %d: atlas %d, pictures %d, warned %q", side, painter.Atlas().Size(), painter.Pictures().Size(), warnings)
		}
	}
}

// A device that answers no largest side at all (Limits' zero value) must not stop the program.
func TestASideOfZeroDoesNotHangThePainter(test *testing.T) {
	painter := newTestPainter(test)
	painter.Warn = func(error) {}
	painter.SetLargestTextureSide(0)
	var list draw2d.List
	list.Text("Harbour", 0, 40, 20, draw2d.Regular, white)
	done := make(chan bool)
	go func() {
		painter.paint(&scene.Overlay{Drawing: &list}, nil, layoutFrame{Width: 800, Height: 600})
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
	unlimited := newTestPainter(test)
	want := textQuads(test, unlimited, &list)
	painter := newTestPainter(test)
	var warnings []error
	painter.Warn = func(problem error) { warnings = append(warnings, problem) }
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
	var warnings []error
	painter.Warn = func(problem error) { warnings = append(warnings, problem) }
	overlay := &scene.Overlay{}
	overlay.AddLabel(&scene.Label{Icon: "sea-serpent", Point: graphics.Vector{0, 0, 0, 1}})
	frame := testFrame()
	for range 3 {
		if quads := painter.paint(overlay, nil, frame); len(quads) != 0 {
			test.Fatalf("an unknown icon alone draws nothing, got %d quads", len(quads))
		}
	}
	if len(warnings) != 1 || !failure.Is(warnings[0], IconUnknown) || !strings.Contains(warnings[0].Error(), "sea-serpent") {
		test.Fatalf("expected one warning, got %v", warnings)
	}
}

// A frame that draws an unknown icon forever keeps nothing of it once told: the list of icons
// the frame could not draw starts empty in every frame, rather than growing by one each frame.
func TestTheIconsAFrameCouldNotDrawAreForgottenOnceTold(test *testing.T) {
	painter := newTestPainter(test)
	painter.Warn = func(error) {}
	overlay := &scene.Overlay{}
	overlay.AddLabel(&scene.Label{Icon: "sea-serpent", Point: graphics.Vector{0, 0, 0, 1}})
	for range 3 {
		painter.paint(overlay, nil, testFrame())
		if held := len(painter.missingIcons); held != 0 {
			test.Fatalf("after a frame the painter still holds %d missing icons, want none", held)
		}
	}
}

func TestWithoutWarnAProblemGoesToTheDefaultLogger(test *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(previous)
	painter := newTestPainter(test)
	painter.Report(AtlasFull)
	if !strings.Contains(logged.String(), "level=WARN") || !strings.Contains(logged.String(), AtlasFull.Name()) {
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
func paintedIcon(test *testing.T, iconFont, icon string) (quads int, warnings []error) {
	test.Helper()
	painter, err := NewPainter(withBuiltInFonts(test, Fonts{Regular: readFontFile(test, "smallfonts/Go-Regular.ttf"), Icons: readFontFile(test, iconFont)}))
	if err != nil {
		test.Fatal(err)
	}
	painter.Warn = func(problem error) { warnings = append(warnings, problem) }
	overlay := &scene.Overlay{}
	overlay.AddLabel(&scene.Label{Icon: icon, Point: graphics.Vector{0, 0, 0, 1}})
	return len(painter.paint(overlay, nil, testFrame())), warnings
}

// An icon the given font lacks draws nothing, as an unknown name does, and so it is reported once,
// as an unknown name is: a program that gave a part of Lucide learns which icon it left out.
func TestAnIconTheGivenFontLacksIsReported(test *testing.T) {
	if _, warnings := paintedIcon(test, "lucide/lucide-small.ttf", "ship"); len(warnings) != 1 || !failure.Is(warnings[0], IconNotInFont) {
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

// Benchmarks of the 2D drawing path (draw2d.List -> Painter -> quads -> vertices). They need
// no OpenGL context: the vertices are filled by AppendQuadVertices, as the OpenGL backends do,
// without the upload.
//
//	go test ./overlay -run xxx -bench . -benchmem

// Benchmarks of the 2D drawing path (draw2d.List -> Painter -> quads -> vertices). They need
// no OpenGL context: the vertices are filled by AppendQuadVertices, as the OpenGL backends do,
// without the upload.
//
//	go test ./overlay -run xxx -bench . -benchmem

// busyEditorList builds a busy editor-like interface: panels with a shadow, a bordered body, a title,
// a clip, and rows of label + bordered button + button text + icon, scrolled so most rows fall
// outside the clip (texts are kept by draw2d and cut by clipQuads). 8 panels x 100 rows = ~2000 commands.
func busyEditorList(list *draw2d.List, panels, rows int) {
	list.Reset()
	ink, surface, line := draw2d.MustHex("#18212e"), draw2d.MustHex("#ffffff"), draw2d.MustHex("#18212e22")
	accent := draw2d.MustHex("#2f6feb")
	for panel := 0; panel < panels; panel++ {
		area := draw2d.Rectangle{X: 8 + float32(panel)*158, Y: 40, Width: 150, Height: 660}
		list.Shadow(area, 8, 12, 4, draw2d.MustHex("#0000003a"))
		list.Rectangle(area, 8, surface, line, 1)
		list.Text(fmt.Sprintf("Panel %d", panel), area.X+12, area.Y+20, 14, draw2d.Bold, ink)
		list.PushClip(area.Inset(4))
		for row := 0; row < rows; row++ {
			y := area.Y + 32 + float32(row)*24 // rows run past the panel bottom: some are clipped away
			list.Text(fmt.Sprintf("Item %d", row), area.X+12, y+16, 13, draw2d.Regular, ink)
			button := draw2d.Rectangle{X: area.X + 64, Y: y + 2, Width: 78, Height: 20}
			list.Rectangle(button, 4, surface.Mix(accent, 0.08), line, 1)
			list.Text("Button", button.X+22, button.Y+14, 13, draw2d.Medium, ink)
			list.Icon("settings", button.X+4, button.Y+3, 14, accent)
		}
		list.PopClip()
	}
}

// busyWidth and busyHeight are the busy frame's size in pixels, busyScale its density.
const busyWidth, busyHeight, busyScale = 2560, 1440, 2

// busyFrame is the frame the busy editor list is painted on.
func busyFrame() layoutFrame {
	return layoutFrame{Width: busyWidth, Height: busyHeight, Scale: busyScale}
}

// A busy frame painted again leaves the atlas as it was: it has nothing new to draw, so the backend
// uploads nothing. The test also logs the frame's size (commands, quads, vertex bytes per upload,
// overdraw at 2560x1440) and what a move to another density adds to the atlas, for whoever tunes
// the painter.
func TestARepeatedFrameLeavesTheAtlasAlone(test *testing.T) {
	var list draw2d.List
	busyEditorList(&list, 8, 100)
	painter := newTestPainter(test)
	layer := &scene.Overlay{Drawing: &list}
	painter.paint(layer, nil, busyFrame()) // warm the atlas
	versionAfterWarm := painter.atlas.Version
	quads := painter.paint(layer, nil, busyFrame())
	if painter.atlas.Version != versionAfterWarm {
		test.Fatalf("a repeated frame changed the atlas")
	}
	area := 0.0
	for _, quad := range quads {
		area += float64(quad.Screen[2]-quad.Screen[0]) * float64(quad.Screen[3]-quad.Screen[1])
	}
	screen := float64(busyWidth * busyHeight)
	vertexBytes := len(quads) * CornersPerQuad * FloatsPerVertex * 4
	test.Logf("commands=%d quads=%d triangles=%d vertexBytes/frame=%d (%.1f KiB) packed=%d B",
		len(list.Commands), len(quads), 2*len(quads), vertexBytes, float64(vertexBytes)/1024, len(quads)*int(unsafe.Sizeof(packedInstance{})))
	test.Logf("blended quad area=%.2f Mpx = %.2fx the %dx%d screen (plus 1x clear)", area/1e6, area/screen, busyWidth, busyHeight)
	test.Logf("atlas %dx%d R8 = %d KiB, entries=%d, version=%d", painter.atlas.Size(), painter.atlas.Size(),
		painter.atlas.Size()*painter.atlas.Size()/1024, len(painter.atlas.entries), painter.atlas.Version)

	// a move to a screen of another density (or the window dragged between displays) asks for new
	// sizes: every glyph, corner and shadow is drawn again into the same, growing atlas
	before, entries := painter.atlas.Version, len(painter.atlas.entries)
	painter.paint(layer, nil, layoutFrame{Width: busyWidth / 2, Height: busyHeight / 2, Scale: 1})
	test.Logf("scale 2 -> 1: +%d entries, %d atlas version bumps (=> one full TexImage2D of %d KiB on the next drawQuads), atlas now %d",
		len(painter.atlas.entries)-entries, painter.atlas.Version-before, painter.atlas.Size()*painter.atlas.Size()/1024, painter.atlas.Size())
}

// BenchmarkPaintingTwoThousandCommands is the per-frame CPU of turning ~2000 commands into quads, atlas warm
// (the steady state when nothing new is drawn).
func BenchmarkPaintingTwoThousandCommands(benchmark *testing.B) {
	var list draw2d.List
	busyEditorList(&list, 8, 100)
	painter := newTestPainter(benchmark)
	layer := &scene.Overlay{Drawing: &list}
	quads := painter.paint(layer, nil, busyFrame())
	benchmark.ReportMetric(float64(len(list.Commands)), "commands")
	benchmark.ReportMetric(float64(len(quads)), "quads")
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for range benchmark.N {
		painter.paint(layer, nil, busyFrame())
	}
}

// BenchmarkHashingAList measures what a "skip the frame when the list did not change" check
// costs: hashing every command (fixed fields and text) with maphash.
func BenchmarkHashingAList(benchmark *testing.B) {
	var list draw2d.List
	busyEditorList(&list, 8, 100)
	seed := maphash.MakeSeed()
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	var sink uint64
	for range benchmark.N {
		sink ^= hashList(seed, &list)
	}
	_ = sink
}

// hashList hashes every command of a list: its fixed fields and its text.
func hashList(seed maphash.Seed, list *draw2d.List) uint64 {
	var hash maphash.Hash
	hash.SetSeed(seed)
	for index := range list.Commands {
		command := &list.Commands[index]
		fixed := *command
		fixed.Text = ""
		hash.Write(unsafe.Slice((*byte)(unsafe.Pointer(&fixed)), unsafe.Sizeof(fixed)))
		hash.WriteString(command.Text)
	}
	return hash.Sum64()
}

func TestPaintingAFrameAfterTheFirstAllocatesNothing(test *testing.T) {
	var list draw2d.List
	busyEditorList(&list, 8, 100)
	painter := newTestPainter(test)
	layer := &scene.Overlay{Drawing: &list, Labels: []*scene.Label{
		{Text: "Near boat", Icon: "sailboat", Badge: "2", Point: graphics.Vector{0, 0, 2, 1}},
		{Text: "Far boat", Point: graphics.Vector{3, 0, -2, 1}},
	}}
	painter.paint(layer, nil, busyFrame()) // the first frame fills the atlas
	allocations := framesAllocations(func() { painter.paint(layer, nil, busyFrame()) })
	if allocations != 0 {
		test.Fatalf("%d frames allocate %v times", framesCounted, allocations)
	}
}

// applicationInk, applicationSurface and applicationLine are the application frame's colours.
var (
	applicationInk     = draw2d.MustHex("#14202f")
	applicationSurface = draw2d.MustHex("#ffffff")
	applicationLine    = draw2d.MustHex("#dde3ea")
)

// applicationList builds a frame like the register's, plus hiddenRows table rows (5 texts each)
// scrolled outside the table's clip.
func applicationList(hiddenRows int) *draw2d.List {
	var list draw2d.List
	texts := []string{"Lighthouses", "North Point", "Rocky island, north shore", "1850", "20 nm", "Lit", "Sort by name", "All", "Export"}
	icons := []string{"lamp", "save", "undo-2", "redo-2", "sun", "moon", "radar", "circle", "settings"}
	for index := range 17 { // separators and bars
		list.Rectangle(draw2d.Rectangle{X: float32(index * 70), Y: 0, Width: 1280, Height: 1}, 0, applicationLine, draw2d.Transparent, 0)
	}
	for index := range 20 { // controls
		list.Rectangle(draw2d.Rectangle{X: float32(20 + index*50), Y: 100, Width: 120, Height: 30}, 6, applicationSurface, applicationLine, 1)
	}
	for index := range 10 { // cards and chips
		list.Rectangle(draw2d.Rectangle{X: float32(20 + index*90), Y: 200, Width: 220, Height: 110}, 10, applicationSurface, draw2d.Transparent, 0)
	}
	for index := range 27 {
		list.Icon(icons[index%len(icons)], float32(10+index*40), 40, 16, applicationInk)
	}
	for index := range 110 { // visible texts, half of them in clipped table cells
		clipped := index%2 == 0
		if clipped {
			list.PushClip(draw2d.Rectangle{X: 240, Y: 300, Width: 700, Height: 380})
		}
		list.Text(texts[index%len(texts)], float32(20+index%10*100), float32(320+index/10*30), 13, draw2d.Weight(index%3), applicationInk)
		if clipped {
			list.PopClip()
		}
	}
	list.PushClip(draw2d.Rectangle{X: 240, Y: 300, Width: 700, Height: 380})
	for row := range hiddenRows { // each cell clips to its own box inside the table's clip
		y := float32(700 + row*40)
		for column := range 5 {
			list.PushClip(draw2d.Rectangle{X: float32(256 + column*130), Y: y, Width: 120, Height: 40})
			list.Text(fmt.Sprintf("Lighthouse %d", row), float32(256+column*130), y+25, 13, draw2d.Regular, applicationInk)
			list.PopClip()
		}
	}
	list.PopClip()
	return &list
}

// BenchmarkPaintingAnApplicationFrame paints a draw list shaped like a desktop application's frame
// (the go-ui register example, cmd/app: about 47 rectangles, 110 lines of text of about 9
// characters and 27 icons, half of them clipped) into quads at 2× density, headless. The
// "hiddenRows" variant adds table rows scrolled out of their clip rectangle, which go-ui still
// emits: draw2d culls rectangles and icons that are wholly clipped away, but never text, so the
// painter lays out every glyph and clipQuads throws the quads away. Run with:
//
//	go test ./overlay -run xxx -bench Application -benchmem
func BenchmarkPaintingAnApplicationFrame(benchmark *testing.B) {
	for _, hiddenRows := range []int{0, 1000} {
		benchmark.Run(fmt.Sprintf("hiddenRows=%d", hiddenRows), func(benchmark *testing.B) {
			painter := newTestPainter(benchmark)
			list := applicationList(hiddenRows)
			layer := &scene.Overlay{Drawing: list}
			frame := layoutFrame{Width: 2560, Height: 1440, Scale: 2}
			quads := painter.paint(layer, nil, frame)
			benchmark.ReportAllocs()
			benchmark.ResetTimer()
			for range benchmark.N {
				quads = painter.paint(layer, nil, frame)
			}
			benchmark.StopTimer()
			benchmark.ReportMetric(float64(len(list.Commands)), "commands/frame")
			benchmark.ReportMetric(float64(len(quads)), "quads/frame")
			benchmark.ReportMetric(float64(len(quads)*6*8*4), "vertexbytes/frame")
		})
	}
}

// A draw list filled anew every frame, as a game's or an interface's is, with its strokes,
// pictures, lights and moving text, allocates nothing once its pictures are made.
func TestADrawListFilledAnewEveryFrameAllocatesNothing(test *testing.T) {
	painter := newTestPainter(test)
	picture := draw2d.NewBlankImage(64, 64)
	var path draw2d.Path
	path.MoveTo(0, 0)
	path.CurveTo(10, 30, 40, 30, 50, 0)
	var list draw2d.List
	step := 0
	frame := func() {
		list.Reset()
		list.Stroke(&path, float32(10+step%5), 20, 1, 2, draw2d.MustHex("#000000"))
		list.Image(picture, draw2d.Rectangle{X: 100, Y: 100, Width: 64, Height: 64}, 8, draw2d.Color{1, 1, 1, 1})
		list.SpriteLight(picture, draw2d.Rectangle{X: 10, Y: 10, Width: 32, Height: 32}, draw2d.Color{1, 1, 1, 1})
		list.Lighting(draw2d.Color{0.5, 0.5, 0.5, 1})
		list.Text("Score", float32(step%30), 40, 13, draw2d.Regular, draw2d.MustHex("#000000"))
		step++
		painter.paint(&scene.Overlay{Drawing: &list}, nil, testFrame())
	}
	frame()
	frame()
	if allocations := framesAllocations(frame); allocations != 0 {
		test.Errorf("a draw list filled anew %d times allocated %v times", framesCounted, allocations)
	}
}

// framesCounted are the frames counted together in one run: AllocsPerRun divides what it counts
// by its runs, rounding down, so one frame a run would hide an allocation made every few frames.
const framesCounted = 100

// framesAllocations counts what framesCounted frames allocate, all of them together.
func framesAllocations(frame func()) float64 {
	return testing.AllocsPerRun(3, func() {
		for range framesCounted {
			frame()
		}
	})
}

// newTestPainter is a painter with the built-in fonts (withBuiltInFonts), failing the test if it
// cannot be made.
func newTestPainter(test testing.TB) *Painter {
	test.Helper()
	painter, err := NewPainter(withBuiltInFonts(test, Fonts{}))
	if err != nil {
		test.Fatal(err)
	}
	return painter
}

// testFrame looks at the origin from 10 units south, on an 800 × 600 screen.
func testFrame() layoutFrame {
	projection := graphics.PerspectiveOpenGL(0.8, 800.0/600.0, 0.1, 100)
	view := graphics.LookAt(graphics.Vector{0, 0, 10, 1}, graphics.Vector{0, 0, 0, 1}, graphics.Vector{0, 1, 0, 0})
	return layoutFrame{ViewProjection: projection.Multiply(view), Width: 800, Height: 600, Scale: 1}
}

// white is the colour most tests draw in.
var white = draw2d.MustHex("#ffffff")

// paintList paints a list in the built-in fonts on an 800 × 600 frame.
func paintList(test *testing.T, list *draw2d.List, scale float32) []Quad {
	test.Helper()
	return paintListIn(test, Fonts{}, list, scale)
}

// paintListIn paints a list in these fonts (and the built-in ones for what they leave empty) on
// an 800 × 600 frame.
func paintListIn(test *testing.T, fonts Fonts, list *draw2d.List, scale float32) []Quad {
	test.Helper()
	painter, err := NewPainter(withBuiltInFonts(test, fonts))
	if err != nil {
		test.Fatal(err)
	}
	return painter.paint(&scene.Overlay{Drawing: list}, nil, layoutFrame{Width: 800, Height: 600, Scale: scale})
}

// paintFrame paints a list with a painter on an 800 × 600 frame at scale 1.
func paintFrame(painter *Painter, list *draw2d.List) []Quad {
	return painter.paint(&scene.Overlay{Drawing: list}, nil, layoutFrame{Width: 800, Height: 600, Scale: 1})
}

// A view with no width or no height (a window minimised, a split screen collapsed) shows nothing:
// no quads, no lights, no lightings and no snapshots.
func TestAViewWithNoWidthOrNoHeightPaintsNothing(test *testing.T) {
	var list draw2d.List
	list.Backdrop(draw2d.Rectangle{X: 10, Y: 10, Width: 50, Height: 50}, 4, 8)
	list.PointLight(30, 30, 5, 20, white)
	list.Lighting(white)
	overlay := &scene.Overlay{Header: []scene.HeaderLine{{Text: "12:00"}}, Drawing: &list,
		Labels: []*scene.Label{{Text: "Quay", Point: graphics.Vector{0, 0, 0, 1}}}}
	painter := newTestPainter(test)
	for _, size := range [][2]int{{0, 600}, {800, 0}, {-1, 600}, {800, -1}} {
		frame := testFrame()
		frame.Width, frame.Height = size[0], size[1]
		quads := painter.paint(overlay, nil, frame)
		if len(quads)+len(painter.Lights())+len(painter.Lightings())+len(painter.Snapshots()) != 0 {
			test.Errorf("a view %d × %d shows nothing, yet painted %d quads, %d lights, %d lightings and %d snapshots",
				size[0], size[1], len(quads), len(painter.Lights()), len(painter.Lightings()), len(painter.Snapshots()))
		}
	}
	if len(painter.paint(overlay, nil, testFrame())) == 0 {
		test.Fatal("the same overlay in a whole view is painted")
	}
}

// A program that asks for icons by names it makes up (read from a file, typed by a person) meets
// a warning for each of the first few hundred, and then no more: the painter's list of names it
// has warned about stays bounded, rather than growing with every new name for as long as it draws.
func TestThePainterRemembersABoundedNumberOfIconNames(test *testing.T) {
	painter := newTestPainter(test)
	warnings := 0
	painter.Warn = func(error) { warnings++ }
	for index := range 2 * mostWarnedNames {
		painter.reportIcon("made-up-"+strconv.Itoa(index), iconUnknown)
	}
	if len(painter.warned) > mostWarnedNames || warnings != mostWarnedNames {
		test.Errorf("%d made-up names: %d remembered and %d warnings; want %d of each",
			2*mostWarnedNames, len(painter.warned), warnings, mostWarnedNames)
	}
}

// The icon font missing is one problem whatever the names asked for, so it is told even after a
// painter has told all the made-up names it remembers: it is what explains every icon not drawn.
func TestAMissingIconFontIsToldPastTheBoundOfNames(test *testing.T) {
	painter := newTestPainter(test)
	var warnings []error
	painter.Warn = func(problem error) { warnings = append(warnings, problem) }
	for index := range mostWarnedNames {
		painter.reportIcon("made-up-"+strconv.Itoa(index), iconUnknown)
	}
	painter.reportIcon("anchor", iconFontAbsent)
	if last := warnings[len(warnings)-1]; !failure.Is(last, IconFontMissing) {
		test.Errorf("after %d names the last warning is %v; want %s", mostWarnedNames, last, IconFontMissing.Name())
	}
}
