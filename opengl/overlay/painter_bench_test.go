package overlay

// Benchmarks of the 2D drawing path (draw2d.List -> Painter -> quads -> vertices). They need
// no OpenGL context: the vertices are filled by AppendQuadVertices, as the OpenGL backends do,
// without the upload.
//
//	go test ./opengl/overlay -run xxx -bench . -benchmem

import (
	"fmt"
	"hash/maphash"
	"strings"
	"testing"
	"unsafe"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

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
func busyFrame() Frame { return Frame{Width: busyWidth, Height: busyHeight, Scale: busyScale} }

// A busy frame painted again leaves the atlas as it was: it has nothing new to draw, so the backend
// uploads nothing. The test also logs the frame's size (commands, quads, vertex bytes per upload,
// overdraw at 2560x1440) and what a move to another density adds to the atlas, for whoever tunes
// the painter.
func TestARepeatedFrameLeavesTheAtlasAlone(test *testing.T) {
	var list draw2d.List
	busyEditorList(&list, 8, 100)
	painter := newTestPainter(test)
	layer := &scene.Overlay{Drawing: &list}
	painter.Paint(layer, nil, busyFrame()) // warm the atlas
	versionAfterWarm := painter.atlas.Version
	quads := painter.Paint(layer, nil, busyFrame())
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
	painter.Paint(layer, nil, Frame{Width: busyWidth / 2, Height: busyHeight / 2, Scale: 1})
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
	quads := painter.Paint(layer, nil, busyFrame())
	benchmark.ReportMetric(float64(len(list.Commands)), "commands")
	benchmark.ReportMetric(float64(len(quads)), "quads")
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for range benchmark.N {
		painter.Paint(layer, nil, busyFrame())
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
	painter.Paint(layer, nil, busyFrame()) // the first frame fills the atlas
	allocations := testing.AllocsPerRun(20, func() { painter.Paint(layer, nil, busyFrame()) })
	if allocations != 0 {
		test.Fatalf("a frame allocates %v times", allocations)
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
//	go test ./opengl/overlay -run xxx -bench Application -benchmem
func BenchmarkPaintingAnApplicationFrame(benchmark *testing.B) {
	for _, hiddenRows := range []int{0, 1000} {
		benchmark.Run(fmt.Sprintf("hiddenRows=%d", hiddenRows), func(benchmark *testing.B) {
			painter, err := NewPainter(Fonts{})
			if err != nil {
				benchmark.Fatal(err)
			}
			list := applicationList(hiddenRows)
			layer := &scene.Overlay{Drawing: list}
			frame := Frame{Width: 2560, Height: 1440, Scale: 2}
			quads := painter.Paint(layer, nil, frame)
			benchmark.ReportAllocs()
			benchmark.ResetTimer()
			for range benchmark.N {
				quads = painter.Paint(layer, nil, frame)
			}
			benchmark.StopTimer()
			benchmark.ReportMetric(float64(len(list.Commands)), "commands/frame")
			benchmark.ReportMetric(float64(len(quads)), "quads/frame")
			benchmark.ReportMetric(float64(len(quads)*6*8*4), "vertexbytes/frame")
		})
	}
}

// BenchmarkPaintingLabels is a frame of world labels, each with a text and a badge, which every
// frame measures and fits again.
func BenchmarkPaintingLabels(benchmark *testing.B) {
	for _, count := range []int{1, 100} {
		benchmark.Run(fmt.Sprintf("labels=%d", count), func(benchmark *testing.B) {
			painter, err := NewPainter(Fonts{})
			if err != nil {
				benchmark.Fatal(err)
			}
			overlay := &scene.Overlay{}
			for index := range count {
				overlay.AddLabel(&scene.Label{Text: fmt.Sprintf("Harbour %d", index), Badge: "12",
					Point: graphics.Vector{float32(index%10) - 5, 0, float32(index/10) - 5, 1}})
			}
			frame := testFrame()
			painter.Paint(overlay, nil, frame)
			benchmark.ReportAllocs()
			benchmark.ResetTimer()
			for range benchmark.N {
				painter.Paint(overlay, nil, frame)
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
	painter.Paint(overlay, nil, frame)
	if allocations := testing.AllocsPerRun(10, func() { painter.Paint(overlay, nil, frame) }); allocations != 0 {
		test.Fatalf("painting the overlay again allocated %v times a frame", allocations)
	}
}

// An interface lays itself out every frame, so measuring a text it measured before allocates
// nothing, in any script, weight or scale it uses.
func TestMeasuringTextAgainAllocatesNothing(test *testing.T) {
	measurer, err := NewMeasurer(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	texts := []string{"Harbour", "Café", "Café", "a longer line of interface text", "Ελληνικά"}
	measure := func() {
		for _, text := range texts {
			measurer.MeasureText(text, 14, draw2d.Regular, 2)
			measurer.MeasureText(text, 16, draw2d.Bold, 1)
		}
	}
	measure()
	if allocations := testing.AllocsPerRun(10, measure); allocations != 0 {
		test.Errorf("measuring the same texts again allocated %v times", allocations)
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
		painter.Paint(&scene.Overlay{Drawing: &list}, nil, testFrame())
	}
	frame()
	frame()
	if allocations := testing.AllocsPerRun(10, frame); allocations != 0 {
		test.Errorf("a draw list filled anew allocated %v times a frame", allocations)
	}
}
