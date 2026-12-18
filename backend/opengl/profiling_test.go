package opengl

import "testing"

// Profiling measures every frame while a benchmark or a statistics panel watches it, so a frame
// measured allocates nothing either: the garbage it made would show in the times it measures.
func TestAFrameMeasuredWithProfilingAllocatesNothing(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	renderer.Shadows.Enabled = true
	renderer.Profiling = true
	world, lens := twoTintedQuads()
	world.Environment.Sky = triangleSky()
	draw := func() { renderer.Draw(world, lens, texturedWidth, texturedHeight, 0) }
	draw()
	if allocations := testing.AllocsPerRun(5, draw); allocations != 0 {
		test.Errorf("a measured frame allocated %v times, want 0", allocations)
	}
	if renderer.Statistics.GPU.Total() <= 0 {
		test.Error("no pass was measured")
	}
}
