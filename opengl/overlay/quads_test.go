package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

func TestClipCutsQuadsAndTheirAtlas(test *testing.T) {
	var list draw2d.List
	list.PushClip(draw2d.Rectangle{X: 0, Y: 0, Width: 50, Height: 50})
	list.Rectangle(draw2d.Rectangle{X: 25, Y: 25, Width: 100, Height: 100}, 0, white, draw2d.Transparent, 0)
	list.PopClip()
	quads := paintList(test, &list, 1)
	if bounds := covered(quads); bounds != [4]float32{25, 25, 50, 50} {
		test.Fatalf("the rectangle is cut to the clip, got %v", bounds)
	}
	quad := Quad{Screen: [4]float32{0, 0, 10, 10}, Atlas: [4]float32{100, 100, 110, 110}}
	cut, visible := clipQuad(quad, [4]float32{5, 0, 20, 20})
	if !visible || cut.Screen[0] != 5 || cut.Atlas[0] != 105 {
		test.Fatalf("the atlas moves with the edge: %+v", cut)
	}
	if _, visible := clipQuad(quad, [4]float32{20, 20, 30, 30}); visible {
		test.Fatal("a quad outside the clip is dropped")
	}
}

// BenchmarkClippingQuads cuts 10 000 quads, a third of them crossing the clip edge.
func BenchmarkClippingQuads(benchmark *testing.B) {
	painter := newTestPainter(benchmark)
	source := make([]Quad, 10000)
	for index := range source {
		x := float32(index%100) * 12
		y := float32(index/100) * 12
		source[index] = Quad{Screen: [4]float32{x, y, x + 10, y + 10}, Atlas: [4]float32{0, 0, 10, 10}, Color: [4]float32{1, 1, 1, 1}}
	}
	clip := rectangle{5, 5, 800, 800}
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for range benchmark.N {
		painter.quads = append(painter.quads[:0], source...)
		painter.clipQuads(0, clip)
	}
}
