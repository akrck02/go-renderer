package openxr

import "testing"

// A frame is given back only once begun, and its panels may be drawn only once its eyes were
// taken: a panel drawn before (or in a frame the runtime will not show) would hand out an image the
// runtime never gave.
func TestAFramesPanelsAreDrawableOnlyOnceItsEyesWereTaken(test *testing.T) {
	var stage frameStage
	if stage.end() {
		test.Fatal("a frame never begun was given back")
	}
	stage.begin()
	if stage.panelsDrawable() {
		test.Fatal("panels are drawable in a frame whose eyes were not taken (ShouldRender false)")
	}
	stage.draw()
	if !stage.panelsDrawable() {
		test.Fatal("panels are not drawable in a drawn frame")
	}
	if !stage.end() || stage.panelsDrawable() || stage.end() {
		test.Error("a drawn frame was not given back exactly once, or its panels stay drawable after it")
	}
}

// Only the panels shown with a size go in the frame, by their index among all made, in the order
// they were made; choosing them allocates nothing, as EndFrame runs every frame.
func TestOnlyShownPanelsWithASizeGoInTheFrameInTheOrderTheyWereMade(test *testing.T) {
	hidden, shown, sizeless, last := DetachedPanel(10, 10), DetachedPanel(10, 10), DetachedPanel(10, 10), DetachedPanel(10, 10)
	shown.Shown, sizeless.Shown, last.Shown = true, true, true
	shown.FitWidth(1)
	last.FitWidth(2)
	panels := []*Panel{hidden, shown, sizeless, last}
	var indices []int
	eachShown(panels, func(index int, _ *Panel) { indices = append(indices, index) })
	if len(indices) != 2 || indices[0] != 1 || indices[1] != 3 {
		test.Fatalf("the frame holds the panels %v, want [1 3]", indices)
	}
	count := 0
	if allocations := testing.AllocsPerRun(100, func() {
		count = 0
		eachShown(panels, func(int, *Panel) { count++ })
	}); allocations != 0 {
		test.Errorf("choosing the shown panels allocates %v times a frame", allocations)
	}
}
