package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// These lock in what a backend relies on from one Painter across frames, before its insides change.

func paintFrame(painter *Painter, list *draw2d.List) []Quad {
	return painter.Paint(&scene.Overlay{Drawing: list}, nil, Frame{Width: 800, Height: 600, Scale: 1})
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

func TestTheAtlasChangesOnlyForCharactersItHasNotDrawn(test *testing.T) {
	painter := newTestPainter(test)
	var list draw2d.List
	list.Text("Harbour", 10, 30, 14, draw2d.Regular, white)
	paintFrame(painter, &list)
	version := painter.Atlas().Version
	paintFrame(painter, &list)
	if painter.Atlas().Version != version {
		test.Fatal("the same text drawn again changed the atlas")
	}
	list.Reset()
	list.Text("Harbour", 10, 30, 37, draw2d.Bold, white) // a size and weight not drawn yet
	paintFrame(painter, &list)
	if painter.Atlas().Version == version {
		test.Fatal("text at a new size left the atlas as it was")
	}
}

func TestASecondPictureAsksOnlyForItsOwnArea(test *testing.T) {
	painter := newTestPainter(test)
	var list draw2d.List
	list.Image(stripes(8, 8), draw2d.Rectangle{Width: 80, Height: 80}, 0, white)
	paintFrame(painter, &list)
	painter.Pictures().Uploaded()
	list.Image(stripes(8, 8), draw2d.Rectangle{X: 100, Width: 80, Height: 80}, 0, white)
	paintFrame(painter, &list)
	whole, areas := painter.Pictures().Pending()
	if whole || len(areas) != 1 {
		test.Fatalf("whole %v, areas %v; want only the new picture's area", whole, areas)
	}
	painter.Pictures().Uploaded()
	if whole, areas := painter.Pictures().Pending(); whole || len(areas) != 0 {
		test.Fatal("Uploaded left something pending")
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

func TestTextAtASecondSizeIsDrawnAtThatSize(test *testing.T) {
	painter := newTestPainter(test)
	height := func(size float32) float32 {
		var list draw2d.List
		list.Text("H", 10, 50, size, draw2d.Regular, white)
		quads := paintFrame(painter, &list)
		if len(quads) != 1 {
			test.Fatalf("an H at %v is %d quads", size, len(quads))
		}
		return quads[0].Screen[3] - quads[0].Screen[1]
	}
	small, large := height(14), height(28)
	if large < small*1.8 || large > small*2.2 {
		test.Fatalf("an H is %v pixels tall at 14 and %v at 28; want about twice", small, large)
	}
}
