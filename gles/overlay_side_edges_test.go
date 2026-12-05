package gles

import (
	"slices"
	"testing"
	"time"
)

// Hunter q, round 42: the overlay's light and backdrop at the edges of the device's largest side.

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

// The picture of light is never larger than the device takes, whatever the frame's shape: odd
// sides, a side far longer than the other, a frame just past a power of two of the side.
func TestThePictureOfLightFitsTheDeviceOnFramesOfAnyShape(test *testing.T) {
	layer, err := newLightLayer(newRecorder())
	if err != nil {
		test.Fatal(err)
	}
	for _, side := range []int{1, 64, 256, 2048} {
		for _, frame := range [][2]int{{1, 1}, {3, 7}, {2*side + 1, 1}, {1, 4*side + 1}, {1001, 777}, {8193, 4097}, {2 * side, 2 * side}} {
			layer.prepare(frame[0], frame[1], side)
			light := layer.target
			if light.width > side || light.height > side || light.width < 1 || light.height < 1 {
				test.Errorf("on a device of %d, a %d × %d frame's light is %d × %d", side, frame[0], frame[1], light.width, light.height)
			}
		}
	}
}

// A device that says nothing of its side (0) gets the light at half resolution, as before limits.
func TestALightWithNoSideIsAtHalfResolution(test *testing.T) {
	layer, err := newLightLayer(newRecorder())
	if err != nil {
		test.Fatal(err)
	}
	layer.prepare(1001, 777, 0)
	if layer.target.width != 500 || layer.target.height != 388 {
		test.Errorf("the light is %d × %d, want 500 × 388", layer.target.width, layer.target.height)
	}
}

// Unlimited (a side of 1 << 30) must not overflow the light's search for a scale where int has 32
// bits (Android on 32-bit ARM, GOARCH=386): 2 × (1 << 30) wraps negative and the loop never ends.
func TestTheLightOfAnUnlimitedDeviceEndsWhereIntHasThirtyTwoBits(test *testing.T) {
	test.Skip("hunter: lightLayer.prepare loops forever on Unlimited where int has 32 bits; run with GOARCH=386 (severity 1)")
	layer, err := newLightLayer(newRecorder())
	if err != nil {
		test.Fatal(err)
	}
	done := make(chan bool)
	go func() {
		layer.prepare(800, 600, Unlimited.LargestTextureSide)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		test.Fatal("preparing the light for an Unlimited device never ended")
	}
	if layer.target.width != 400 {
		test.Errorf("the light is %d wide, want 400", layer.target.width)
	}
}
