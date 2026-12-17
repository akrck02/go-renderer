package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// A constellation's line that names a star it does not have, one past the last or below the first,
// is left out, and the lines beside it are kept: a hand-written sky must not crash the frame.
func TestAConstellationLineNamingAStarItLacksIsLeftOut(test *testing.T) {
	constellation := scene.Constellation{
		Stars: []graphics.Vector{{0, 1, 0}, {1, 0, 0}},
		Lines: [][2]int{{0, 1}, {0, 2}, {2, 1}, {-1, 0}},
	}
	vertices, pointCount, lineRanges := ConstellationVertices([]scene.Constellation{constellation})
	if pointCount != 2 || len(lineRanges) != 1 || lineRanges[0].First != 2 || lineRanges[0].Count != 2 {
		test.Fatalf("%d points and line ranges %+v, want 2 points and one line of 2 vertices after them", pointCount, lineRanges)
	}
	if len(vertices) != 4*3 {
		test.Errorf("%d floats, want the 2 stars and the one kept line's 2 ends", len(vertices))
	}
}
