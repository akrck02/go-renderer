package gles

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/opengl/overlay"
)

// The device-limits plan's step 6 (plans/device-limits/final.md): the overlay keeps what it
// draws into within the device's largest texture.

// black is the background the frames are drawn on.
var black = draw2d.MustHex("#000000")

// newSmallFlatRenderer is a FlatRenderer on a device of textures side texels a side at most, and
// the notices it reports.
func newSmallFlatRenderer(test *testing.T, side int) (*recorder, *FlatRenderer, *[]string) {
	test.Helper()
	fake := newRecorder()
	fake.limits = Limits{LargestTextureSide: side, ReadsLargeIndices: true}
	renderer, err := NewFlatRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	reported := &[]string{}
	renderer.quads.painter.Warn = func(message string) { *reported = append(*reported, message) }
	return fake, renderer, reported
}

// The atlas the text is drawn from never grows past the device's largest texture.
func TestTheAtlasStaysWithinTheDevicesLargestTexture(test *testing.T) {
	const side = 128
	_, renderer, _ := newSmallFlatRenderer(test, side)
	list := &draw2d.List{}
	for size := float32(8); size < 200; size += 4 {
		list.Text("The quick brown fox jumps over the lazy dog", 10, size, size, draw2d.Regular, draw2d.MustHex("#ffffff"))
	}
	renderer.Draw(list, black, 800, 600, 1)
	if atlas := renderer.quads.painter.Atlas().Size(); atlas > side {
		test.Errorf("the atlas is %d texels a side on a device of %d", atlas, side)
	}
}

// The picture of light is drawn at half the screen's resolution, or coarser when that would
// still be larger than the device's largest texture.
func TestThePictureOfLightFitsTheDevice(test *testing.T) {
	cases := []struct {
		side          int
		width, height int
	}{
		{side: 4096, width: 400, height: 300}, // half of 800 × 600, as on any device
		{side: 256, width: 200, height: 150},  // a quarter
		{side: 128, width: 100, height: 75},   // an eighth
	}
	for _, each := range cases {
		_, renderer, _ := newSmallFlatRenderer(test, each.side)
		renderer.Draw(litPanelFrame(), black, 800, 600, 1)
		light := renderer.quads.lights.target
		if light.width != each.width || light.height != each.height {
			test.Errorf("on a device of %d the light is %d × %d, want %d × %d", each.side, light.width, light.height, each.width, each.height)
		}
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

// A frame within the device's largest texture keeps its blur.
func TestABackdropOverAFrameTheDeviceTakesIsBlurred(test *testing.T) {
	fake, renderer, reported := newSmallFlatRenderer(test, 1024)
	renderer.Draw(litPanelFrame(), black, 800, 600, 1)
	if fake.snapshots != 1 || len(*reported) != 0 {
		test.Errorf("%d snapshots and notices %q, want one snapshot and none", fake.snapshots, *reported)
	}
}
