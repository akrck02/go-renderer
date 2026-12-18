package rules

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/internal/grapheme"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
	"github.com/akrck02/go-renderer/viewpoint/camera"
)

// countedLength is how many things each case below holds (vertices, versions, notices,
// characters), so "one past the end" is this.
const countedLength = 3

// badCounts are the indices and counts a program may hand in by mistake: one before the first,
// nothing, one past the end and the largest int, which a sum past it wraps to negative.
var badCounts = []int{-1, 0, countedLength, math.MaxInt}

// badCountCase is a public function that takes an index or a count; check hands it the bad value,
// goes on as a program would, and says what went wrong ("" for nothing). broken holds the values
// it is known to mishandle, by their label, with a hunter's skip message.
type badCountCase struct {
	name   string
	check  func(value int) string
	broken map[string]string
}

// countLabel names a bad count in the table's messages and broken maps.
func countLabel(value int) string {
	switch value {
	case math.MaxInt:
		return "MaxInt"
	case countedLength:
		return "one past the end"
	}
	return fmt.Sprint(value)
}

// pastTheEnds marks every index outside what is held (-1, one past the end, MaxInt) as one bug.
func pastTheEnds(bug string) map[string]string {
	return map[string]string{"-1": bug, "one past the end": bug, "MaxInt": bug}
}

// threeVertices is a mesh of countedLength vertices with countedLength - 1 simpler versions.
func threeVertices() *scene.Mesh {
	simpler := &scene.Mesh{Positions: []float32{0, 0, 0}}
	return &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0},
		Details: []scene.DetailLevel{{Mesh: simpler, ScreenSize: 0.5}, {Mesh: simpler, ScreenSize: 0.1}}}
}

// meshCountCases take an index into a mesh: a version, a vertex.
func meshCountCases() []badCountCase {
	return []badCountCase{
		{name: "scene.Mesh.Level (index)", check: func(value int) string {
			if threeVertices().Level(value) == nil {
				return "no mesh"
			}
			return ""
		}},
		{name: "scene.Mesh.Vertex (index)", check: func(value int) string {
			vertex := threeVertices().Vertex(uint32(value))
			if vertex[3] != 1 {
				return fmt.Sprintf("the vertex is %v", vertex)
			}
			return ""
		}, broken: pastTheEnds("hunter: Vertex indexes Positions without a check, so an index past the last vertex panics, which its comment never says (round 352)")},
	}
}

// sceneCountCases take an index or a count of what a scene holds.
func sceneCountCases() []badCountCase {
	return []badCountCase{
		{name: "scene.Instances.MarkChanged (index)", check: func(value int) string {
			instances := &scene.Instances{Transforms: make([]graphics.Matrix, countedLength)}
			first := instances.TakeChanges()
			instances.MarkChanged(value)
			instances.TakeChanges()
			instances.MarkChanged(1) // a good mark after the bad one is still told
			instances.TakeChanges()
			if changed, whole := instances.ChangedSince(first); !whole && !slices.Contains(changed, 1) {
				return fmt.Sprintf("after a mark of %d, instance 1 marked changed is not told: %v", value, changed)
			}
			return ""
		}},
		{name: "scene.Overlay.MaximumNotices (count)", check: func(value int) string {
			notices := &scene.Overlay{MaximumNotices: value}
			for range countedLength {
				notices.AddNotice("anchor", "boat in", graphics.Vector{})
			}
			if shown := len(notices.VisibleNotices()); shown < 1 || shown > countedLength {
				return fmt.Sprintf("%d of %d notices shown", shown, countedLength)
			}
			return ""
		}},
	}
}

// screenCountCases take a count or an index of what is drawn or touched on screen.
func screenCountCases(painter *overlay.Painter) []badCountCase {
	white := draw2d.Color{1, 1, 1, 1}
	return []badCountCase{
		{name: "overlay.Painter.SetLargestTextureSide (side)", check: func(value int) string {
			painter.SetLargestTextureSide(value)
			painter.SetLargestTextureSide(4096) // a device that answers after all
			var list draw2d.List
			list.Text("harbour", 10, 40, 14, draw2d.Regular, white)
			if len(painter.PaintList(&list, 640, 480, 1)) == 0 {
				return "after a side of " + countLabel(value) + ", a text is never drawn again"
			}
			return ""
		}},
		{name: "draw2d.List.SetLayer (layer)", check: func(value int) string {
			var list draw2d.List
			list.SetLayer(value)
			list.Rectangle(draw2d.Rectangle{X: 10, Y: 10, Width: 50, Height: 50}, 4, white, white, 1)
			if len(painter.PaintList(&list, 640, 480, 1)) == 0 {
				return "a rectangle on that layer is not drawn"
			}
			return ""
		}},
		{name: "input.Feed.SetTouch and LiftTouch (finger)", check: func(value int) string {
			state := input.NewState()
			var pointer input.TouchPointer
			pointer.Begin(state, int64(value), 100, 100, 1)
			pointer.End(state, int64(value), 100, 100, 1)
			pointer.Begin(state, 7, 200, 200, 1) // the next finger is the pointer again
			if state.CursorX != 200 {
				return fmt.Sprintf("after finger %d, the next finger leaves the cursor at %v", value, state.CursorX)
			}
			return ""
		}},
	}
}

// otherCountCases take a count of turns, or an index into a text.
func otherCountCases() []badCountCase {
	return []badCountCase{
		{name: "camera.Map.Turns (quarter turns)", check: func(value int) string {
			view := camera.NewMap(graphics.Vector{0, 0, 0, 1}, 100)
			view.Turns = value
			var lens viewpoint.Lens
			view.Update(input.NewState(), 1.0/60, &lens)
			if !lensIsFinite(lens) || !isFinite(view.Heading()) {
				return fmt.Sprintf("the map faces %v", view.Heading())
			}
			return ""
		}},
		{name: "grapheme.StartsCluster (index)", check: func(value int) string {
			grapheme.StartsCluster([]rune("sea"), value)
			return ""
		}, broken: pastTheEnds("hunter: StartsCluster reads text[index] and text[index-1] unchecked, so an index outside the text panics, which its comment never says (round 352)")},
	}
}

// Every index and count the module's functions take meets the same bad values alike: none
// panics where its comment does not say it may, and none leaves a state that a good value after
// it cannot mend. An index past the end is a program's commonest slip; a panic deep in a frame,
// or a mark lost for good, is found far from it.
func TestEveryIndexOrCountTakesTheSameBadValuesAlike(test *testing.T) {
	painter, err := overlay.NewPainter(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	for _, each := range slices.Concat(meshCountCases(), sceneCountCases(), screenCountCases(painter), otherCountCases()) {
		for _, value := range badCounts {
			label := countLabel(value)
			if bug, known := each.broken[label]; known {
				test.Logf("%s with %s skipped: %s", each.name, label, bug)
				continue
			}
			trouble := checkCatchingPanics(func(float64) string { return each.check(value) }, 0)
			if trouble != "" {
				test.Errorf("%s with %s: %s", each.name, label, trouble)
			}
		}
	}
}
