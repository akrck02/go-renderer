package frameloop

import (
	"testing"

	"github.com/akrck02/go-renderer/window"
)

// A program that draws continuously draws its next frame at once, and one that draws on demand
// only after a frame that had input: the frame after it lays out what the input changed.
func TestAFrameIsFollowedAtOnceWhenContinuousOrAfterInput(test *testing.T) {
	for _, each := range []struct {
		name                    string
		drawsOnDemand, hadInput bool
		want                    bool
	}{
		{"a continuous program's frame", false, false, true},
		{"a continuous program's frame with input", false, true, true},
		{"a frame on demand with input", true, true, true},
		{"a frame on demand without input", true, false, false},
	} {
		if got := FollowedAtOnce(each.drawsOnDemand, each.hadInput); got != each.want {
			test.Errorf("%s: followed at once %v, want %v", each.name, got, each.want)
		}
	}
}

// A new surface (back from the background) is empty, and one behind its window's new size takes
// that size only once a frame is shown: each is painted even when the frame repeats the last one,
// or ran no step. Otherwise a frame is painted only when it stepped and its picture changed.
func TestAFreshOrResizedSurfaceIsPaintedEvenWhenTheFrameRepeats(test *testing.T) {
	repeats := &window.Application{Unchanged: func(*window.Application) bool { return true }}
	changes := &window.Application{}
	for _, each := range []struct {
		name                   string
		app                    *window.Application
		fresh, behind, stepped bool
		want                   bool
	}{
		{"a fresh surface, the frame repeated", repeats, true, false, true, true},
		{"a fresh surface, no step", changes, true, false, false, true},
		{"a surface behind its window, the frame repeated", repeats, false, true, true, true},
		{"a step whose frame repeats", repeats, false, false, true, false},
		{"a step whose frame changed", changes, false, false, true, true},
		{"no step", changes, false, false, false, false},
	} {
		if got := PaintWanted(each.app, each.fresh, each.behind, each.stepped); got != each.want {
			test.Errorf("%s: painted %v, want %v", each.name, got, each.want)
		}
	}
}
