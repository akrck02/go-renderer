package gles

import (
	"errors"
	"testing"
	"time"
)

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

// unlimited (a side of 1 << 30) must not overflow the light's search for a scale where int has 32
// bits (Android on 32-bit ARM, GOARCH=386): 2 × (1 << 30) wraps negative and the loop never ends.
func TestTheLightOfAnUnlimitedDeviceEndsWhereIntHasThirtyTwoBits(test *testing.T) {
	layer, err := newLightLayer(newRecorder())
	if err != nil {
		test.Fatal(err)
	}
	done := make(chan bool)
	go func() {
		layer.prepare(800, 600, unlimited.LargestTextureSide)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		test.Fatal("preparing the light for an unlimited device never ended")
	}
	if layer.target.width != 400 {
		test.Errorf("the light is %d wide, want 400", layer.target.width)
	}
}

// A light layer whose shaders do not link leaves no program behind, whichever link fails. The
// pass goes on without lights and keeps no layer to delete, so Release, which "deletes everything
// the renderer made in its context: its programs", would never reach a program left here.
func TestALightLayerThatCannotBeMadeLeavesNoProgramBehind(test *testing.T) {
	const programsInALightLayer = 2
	for failAt := 1; failAt <= programsInALightLayer; failAt++ {
		fake := &failingLinks{recorder: newRecorder(), failAt: failAt, live: map[Program]bool{}}
		if _, err := newLightLayer(fake); !errors.Is(err, ProgramNotLinked) {
			test.Fatalf("link %d failing: %v, want %s", failAt, err, ProgramNotLinked.Name())
		}
		if len(fake.live) != 0 {
			test.Errorf("link %d of %d failing leaves %d programs undeleted", failAt, programsInALightLayer, len(fake.live))
		}
	}
}

// A window resized in one direction only gets a picture of light of its new size: the layer keeps
// its picture only when both sides stay the same.
func TestThePictureOfLightFollowsAResizeInOneDirection(test *testing.T) {
	layer, err := newLightLayer(newRecorder())
	if err != nil {
		test.Fatal(err)
	}
	layer.prepare(800, 600, 0)
	layer.prepare(1000, 600, 0)
	if layer.target.width != 500 || layer.target.height != 300 {
		test.Errorf("after widening, the light is %d × %d, want 500 × 300", layer.target.width, layer.target.height)
	}
	layer.prepare(1000, 800, 0)
	if layer.target.width != 500 || layer.target.height != 400 {
		test.Errorf("after heightening, the light is %d × %d, want 500 × 400", layer.target.width, layer.target.height)
	}
}
