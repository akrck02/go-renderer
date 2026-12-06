package overlay

import (
	"fmt"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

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

// An overlay is painted every frame, so painting one again (a header and labels, with texts cut
// to fit) allocates nothing: a crowded map would otherwise make garbage for every label. Notices
// are left out: scene.Overlay.VisibleNotices makes their list anew.
func TestPaintingTheSameOverlayAgainAllocatesNothing(test *testing.T) {
	painter := newTestPainter(test)
	overlay := &scene.Overlay{Header: []scene.HeaderLine{{Text: "Harbour"}, {Text: strings.Repeat("a long second line ", 20)}}}
	for index := range 20 {
		overlay.AddLabel(&scene.Label{Text: fmt.Sprintf("Quay %d %s", index, strings.Repeat("w", 40)), Badge: "3",
			Point: graphics.Vector{float32(index%5) - 2, 0, float32(index/5) - 2, 1}})
	}
	frame := testFrame()
	painter.Paint(overlay, nil, frame)
	if allocations := testing.AllocsPerRun(10, func() { painter.Paint(overlay, nil, frame) }); allocations != 0 {
		test.Fatalf("painting the overlay again allocated %v times a frame", allocations)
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
