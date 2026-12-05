package overlay

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 41: the painter's largest texture side set late, or smaller than what it holds.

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

// A few words that fit the device's atlas on their own are drawn whole, even when the face's
// common characters, drawn ahead of need, do not all fit: a 2,048-texel GPU, a 200-pixel title.
func TestATitleThatFitsIsDrawnThoughTheCommonCharactersDoNot(test *testing.T) {
	test.Skip("hunter: prebuilding the face's 199 common characters fills a device-sized atlas, so a title's é and € are not drawn (severity 2)")
	var list draw2d.List
	list.Text("Café 10 €", 0, 300, 200, draw2d.Regular, white)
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
	if drawn := textQuads(test, painter, &list); drawn != want {
		test.Errorf("the title drew %d quads on a 2,048 atlas, %d without a limit; warned %q", drawn, want, warnings)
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
	test.Skip("hunter: SetLargestTextureSide(0) makes shelves.place double a side of 0 forever (severity 1)")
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
