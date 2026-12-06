package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 114: the quest's labels chapter (lesson 4) says a label on a node "follows the
// tower, and hides with it", and that a program keeps the pointer to change the label later
// (label.Text, label.Hidden) or remove it (Overlay.RemoveLabel).

// labelQuads paints a scene's overlay as a frame would and counts its quads.
func labelQuads(test *testing.T, painter *Painter, world *scene.Scene) int {
	test.Helper()
	return len(painter.PaintScene(world, testFrame().ViewProjection, 800, 600, 1))
}

// A label changed through its pointer shows the change at the next frame: hidden, it draws
// nothing; shown with a longer text, it draws more; on a hidden node, or removed, nothing.
func TestALabelChangedThroughItsPointerShowsTheChange(test *testing.T) {
	painter, err := NewPainter(Fonts{Regular: readFontFile(test, "smallfonts/Go-Regular.ttf")})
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
