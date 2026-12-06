package sceneplan

import (
	"math"
	"testing"
)

// Hunter q, round 142: a transparent command whose distance is not a number, among others.

// Transparent commands are drawn farthest first, so each blends over what is behind it. One whose
// place is not a number (a node moved by a NaN, which the walk does not leave out) has a distance
// that is neither nearer nor farther than any: compared as equal to every other, it lets the sort
// leave a near pane before a far one that it stands between, and the far one is drawn over it.
// The order of the commands that do have a distance must not depend on it.
func TestATransparentCommandWithoutADistanceLeavesTheOthersFarthestFirst(test *testing.T) {
	test.Skip("hunter: a transparent command whose distance is NaN compares equal to all, so the stable sort keeps a near pane before a far one that it stands between (severity 2, pre-existing)")
	near := Command{Transparent: true, SquaredCameraDistance: 1}
	lost := Command{Transparent: true, SquaredCameraDistance: float32(math.NaN())}
	far := Command{Transparent: true, SquaredCameraDistance: 100}
	commands := []Command{near, lost, far}
	sortOpaqueBeforeTransparent(commands)
	order := []float32{}
	for _, command := range commands {
		if !math.IsNaN(float64(command.SquaredCameraDistance)) {
			order = append(order, command.SquaredCameraDistance)
		}
	}
	if order[0] < order[1] {
		test.Errorf("the transparent commands with a distance are drawn %v, want the farthest first", order)
	}
}
