package gles

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// A window resized again and again, its panels blurring what is behind them, keeps one set of
// the blur's textures and framebuffers: each size's are deleted when the next is made.
func TestAWindowResizedManyTimesKeepsOneSetOfBlurTargets(test *testing.T) {
	const sizes = 20
	counter := newGPUCounter()
	renderer := flatRendererOn(test, counter)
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
	if !slices.Equal(*reported, []error{BackdropUnblurred}) {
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
	}{{800, 600, 1}, {801, 600, 1}, {800, 801, 1}, {800, 600, 2}, {801, 600, 2}, {640, 480, 3}, {640, 800, 4}}
	for _, step := range steps {
		renderer.Draw(litPanelFrame(), black, step.width, step.height, 1)
		if fake.snapshots != step.snapshots {
			test.Fatalf("after a %d × %d frame, %d snapshots, want %d", step.width, step.height, fake.snapshots, step.snapshots)
		}
	}
	if shown := fake.floats[fake.uniforms["blurShown"]]; shown == 0 {
		test.Error("the last frame fits, yet its backdrops read no blur")
	}
	if !slices.Equal(*reported, []error{BackdropUnblurred}) {
		test.Errorf("the program was told %q, want the unblurred backdrop once", *reported)
	}
}

// targetSide is a blur target's width and height.
func targetSide(made target) [2]int { return [2]int{made.width, made.height} }

// The blur's copy of the screen, its halvings and its spare follow a window resized in one
// direction only, and the spare is the size of the smallest halving (or of the copy with none).
// Prepared again at the same size, the blur makes nothing new: a frame would otherwise add a
// texture every time.
func TestTheBlursTargetsFollowEveryResizeAndAreMadeOnce(test *testing.T) {
	fake := newRecorder()
	blur := &backdropBlur{functions: fake}
	steps := []struct {
		width, height, halvings int
		smallest                [2]int
	}{{800, 600, 2, [2]int{200, 150}}, {800, 500, 2, [2]int{200, 125}}, {800, 500, 0, [2]int{800, 500}}, {600, 500, 1, [2]int{300, 250}}}
	for _, step := range steps {
		blur.prepare(step.width, step.height, step.halvings)
		if copied := targetSide(blur.copy); copied != [2]int{step.width, step.height} {
			test.Fatalf("at %d × %d the copy is %v", step.width, step.height, copied)
		}
		if spare := targetSide(blur.spare); spare != step.smallest {
			test.Fatalf("at %d × %d with %d halvings the spare is %v, want %v", step.width, step.height, step.halvings, spare, step.smallest)
		}
	}
	made := fake.nextHandle
	blur.prepare(600, 500, 1)
	if fake.nextHandle != made || len(blur.levels) != 1 {
		test.Errorf("prepared again at the same size, the blur made %d handles and holds %d halvings", fake.nextHandle-made, len(blur.levels))
	}
}

// unitRecorder keeps the texture bound on each texture unit.
type unitRecorder struct {
	*recorder
	unit  Enum
	bound map[Enum]Texture
}

func (fake *unitRecorder) SelectTextureUnit(unit Enum) { fake.unit = unit }
func (fake *unitRecorder) BindTexture(_ Enum, texture Texture) {
	fake.bound[fake.unit] = texture
}

// The backdrops read the blurred screen from their own texture unit, the one the shader's
// sampler names: bound on another, they would frost with whatever that unit held.
func TestTheBlurredScreenIsBoundOnTheBackdropsUnit(test *testing.T) {
	fake := &unitRecorder{recorder: newRecorder(), bound: map[Enum]Texture{}}
	renderer := flatRendererOn(test, fake)
	renderer.Draw(litPanelFrame(), black, 800, 600, 1)
	blur := renderer.quads.blur
	if blur == nil {
		test.Fatal("the frame took no snapshot")
	}
	read := fake.bound[TextureUnit0+blurredTextureUnit]
	if read == 0 || (read != blur.copy.texture && !slices.ContainsFunc(blur.levels, func(level target) bool { return level.texture == read })) {
		test.Errorf("unit %d holds texture %d, not the blurred screen", blurredTextureUnit, read)
	}
}
