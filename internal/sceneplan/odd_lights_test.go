package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 68: lights whose numbers are not a light's.

// A light whose reach or place is not a number lights nothing: compared with NaN, an "out of
// reach" test is false, so such a light used to be taken by every draw, nearest of all, and its NaN
// radius or position reached the shader, which shaded the whole scene NaN. An endless reach fades
// by Inf/Inf, a NaN too.
func TestALightThatIsNotANumberLightsNothing(test *testing.T) {
	notANumber := float32(math.NaN())
	nowhere := lamp(0, 0, 0, 2)
	nowhere.Position[0] = notANumber
	for name, light := range map[string]scene.PointLight{
		"reach": lamp(100, 0, 0, notANumber), "place": nowhere, "endless reach": lamp(100, 0, 0, float32(math.Inf(1))),
	} {
		if crate := planWithLights([]scene.PointLight{light}).Commands[0].Lights; crate.Count != 0 {
			test.Errorf("a light whose %s is not a number is taken by the crate: %+v", name, crate)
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
