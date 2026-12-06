package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 68: lights whose numbers are not a light's.

// A light whose reach or place is not a number lights nothing: compared with NaN, the "out of
// reach" test is false, so the light is taken by every draw, nearest of all, and its NaN radius
// (min and max keep a NaN) or position reaches the shader, which shades the whole scene NaN.
func TestALightThatIsNotANumberLightsNothing(test *testing.T) {
	test.Skip("hunter: a point light with Outer or a position of NaN passes nearestLights' reach test (NaN >= x is false) and is taken by every draw, its NaN going to the shader (severity 1, pre-existing)")
	notANumber := float32(math.NaN())
	nowhere := lamp(0, 0, 0, 2)
	nowhere.Position[0] = notANumber
	for name, light := range map[string]scene.PointLight{"reach": lamp(100, 0, 0, notANumber), "place": nowhere} {
		if crate := planWithLights([]scene.PointLight{light}).Commands[0].Lights; crate.Count != 0 {
			test.Errorf("a light whose %s is NaN is taken by the crate: %+v", name, crate)
		}
	}
}

// A light of no reach, or a negative one, lights nothing, and one of no intensity adds nothing.
func TestALightOfNoReachLightsNothing(test *testing.T) {
	for _, outer := range []float32{0, -5} {
		if crate := planWithLights([]scene.PointLight{lamp(0, 0, 0, outer)}).Commands[0].Lights; crate.Count != 0 {
			test.Errorf("a light reaching %v is taken by the crate: %+v", outer, crate)
		}
	}
	dark := lamp(0, 0, 0, 5)
	dark.Color[3] = 0
	if colour := planWithLights([]scene.PointLight{dark}).Lights[0].Color; colour[0] != 0 || colour[1] != 0 || colour[2] != 0 {
		test.Errorf("a light of no intensity shines %v", colour)
	}
}
