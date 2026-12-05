package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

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

func TestTextOnTheDrawingShowsItsEmojiInColour(test *testing.T) {
	painter := emojiPainter(test)
	var list draw2d.List
	list.Text("Sea 🌊", 10, 30, 16, draw2d.Regular, draw2d.MustHex("#ffffff"))
	if count := picturedQuads(painter.Paint(&scene.Overlay{Drawing: &list}, nil, testFrame())); count != 1 {
		test.Fatalf("the wave drew %d pictures, wanted 1", count)
	}
}

func TestALabelAndANoticeShowTheirEmojiInColourAsTheGuidesSay(test *testing.T) {
	painter := emojiPainter(test)
	sea := &scene.Node{Name: "sea"}
	labelled := &scene.Overlay{Labels: []*scene.Label{{Node: sea, Text: "Sea 🌊"}}}
	if count := picturedQuads(painter.Paint(labelled, map[*scene.Node]graphics.Matrix{sea: graphics.Identity()}, testFrame())); count != 1 {
		test.Errorf("the label's wave drew %d pictures, wanted 1", count)
	}
	noticed := &scene.Overlay{}
	noticed.AddNotice("", "Sea 🌊", graphics.Vector{})
	if count := picturedQuads(painter.Paint(noticed, nil, testFrame())); count != 1 {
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
