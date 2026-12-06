package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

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
