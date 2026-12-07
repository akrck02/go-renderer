package gles

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/opengl/overlay"
)

// A window resized again and again, its panels blurring what is behind them, keeps one set of
// the blur's textures and framebuffers: each size's are deleted when the next is made.
func TestAWindowResizedManyTimesKeepsOneSetOfBlurTargets(test *testing.T) {
	const sizes = 20
	counter := newGPUCounter()
	renderer, err := NewFlatRenderer(counter, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	var list draw2d.List
	panel := draw2d.Rectangle{X: 20, Y: 20, Width: 200, Height: 100}
	list.Backdrop(panel, 12, 24)
	list.Rectangle(panel, 12, draw2d.MustHex("#ffffff20"), draw2d.Transparent, 0)
	renderer.Draw(&list, draw2d.MustHex("#202020"), 800, 600, 1)
	textures, framebuffers := counter.live("texture"), counter.live("framebuffer")
	if counter.made["framebuffer"] == 0 {
		test.Fatal("the backdrop made no framebuffer: the frame did not blur")
	}
	for size := range sizes {
		renderer.Draw(&list, draw2d.MustHex("#202020"), 400+30*size, 300+20*size, 1)
	}
	renderer.Draw(&list, draw2d.MustHex("#202020"), 800, 600, 1)
	if counter.live("texture") > textures || counter.live("framebuffer") > framebuffers {
		test.Errorf("after %d sizes the context holds %d textures and %d framebuffers, %d and %d at first",
			sizes, counter.live("texture"), counter.live("framebuffer"), textures, framebuffers)
	}
}

// A frame larger than the device's largest texture cannot be copied for the blur: its backdrops
// leave the pixels under them as they are (the blur's uniform says nothing was blurred), and the
// program is told once, however many frames.
func TestABackdropOverAFrameLargerThanTheDeviceIsLeftUnblurredAndToldOnce(test *testing.T) {
	fake, renderer, reported := newSmallFlatRenderer(test, 512)
	renderer.Draw(litPanelFrame(), black, 800, 600, 1)
	renderer.Draw(litPanelFrame(), black, 800, 600, 1)
	if fake.snapshots != 0 {
		test.Errorf("the frame wider than the device was copied %d times for the blur", fake.snapshots)
	}
	if shown := fake.floats[fake.uniforms["blurShown"]]; shown != 0 {
		test.Errorf("the backdrops read a blur that was never made (blurShown %v)", shown)
	}
	if !slices.Equal(*reported, []string{BackdropUnblurred.Error()}) {
		test.Errorf("the program was told %q, want the unblurred backdrop once", *reported)
	}
}

// A frame exactly as wide as the device's largest texture is copied and blurred; one pixel more is
// not; and a window resized back and forth across the side blurs again whenever it fits, telling
// the program once.
func TestABackdropBlursUpToExactlyTheDevicesSideAcrossResizes(test *testing.T) {
	fake, renderer, reported := newSmallFlatRenderer(test, 800)
	steps := []struct {
		width, height int
		snapshots     int
	}{{800, 600, 1}, {801, 600, 1}, {800, 801, 1}, {800, 600, 2}, {801, 600, 2}, {640, 480, 3}}
	for _, step := range steps {
		renderer.Draw(litPanelFrame(), black, step.width, step.height, 1)
		if fake.snapshots != step.snapshots {
			test.Fatalf("after a %d × %d frame, %d snapshots, want %d", step.width, step.height, fake.snapshots, step.snapshots)
		}
	}
	if shown := fake.floats[fake.uniforms["blurShown"]]; shown == 0 {
		test.Error("the last frame fits, yet its backdrops read no blur")
	}
	if !slices.Equal(*reported, []string{BackdropUnblurred.Error()}) {
		test.Errorf("the program was told %q, want the unblurred backdrop once", *reported)
	}
}
