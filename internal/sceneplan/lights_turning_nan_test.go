package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Hunter q, round 83: lights whose numbers stop being numbers while a scene plays.

// A light that becomes NaN between two frames of one planner is left out from that frame on, and
// taken again once it is a number again: the planner keeps nothing of an earlier frame's lights.
func TestALightThatBecomesNotANumberMidSceneIsLeftOutAndComesBack(test *testing.T) {
	world := scene.New()
	world.Nodes = []*scene.Node{{Name: "crate", Mesh: unitCube()}}
	world.Lights = []scene.PointLight{lamp(1.5, 0, 0, 2)}
	lens := viewpoint.Lens{Position: graphics.Vector{0, 2, 10, 1}, Up: graphics.Vector{0, 1, 0, 0}, Near: 0.1, Far: 100}
	planner := NewPlanner(MergingStore{})
	notANumber := float32(math.NaN())
	steps := []struct {
		change func(*scene.PointLight)
		taken  int
	}{
		{func(*scene.PointLight) {}, 1},
		{func(light *scene.PointLight) { light.Position[2] = notANumber }, 0},
		{func(light *scene.PointLight) { light.Position[2] = 0 }, 1},
		{func(light *scene.PointLight) { light.Outer = notANumber }, 0},
		{func(light *scene.PointLight) { light.Outer = 2 }, 1},
	}
	for frame, step := range steps {
		step.change(&world.Lights[0])
		crate := planner.Plan(world, lens, 640, 480, ShadowSettings{}).Commands[0].Lights
		if crate.Count != step.taken {
			test.Errorf("frame %d: the crate takes %d lights; want %d", frame, crate.Count, step.taken)
		}
	}
}

// A light in reach whose inner radius or intensity is NaN lights nothing either: the frame's
// light keeps the NaN (Go's min and max return NaN when given one), and the shaders' fade or
// colour turns the whole draw NaN, as a NaN reach did before it was left out.
func TestALightInReachWithANaNInnerRadiusOrIntensityLightsNothing(test *testing.T) {
	notANumber := float32(math.NaN())
	nanInner := lamp(1.5, 0, 0, 2)
	nanInner.Inner = notANumber
	nanIntensity := lamp(1.5, 0, 0, 2)
	nanIntensity.Color[3] = notANumber
	for name, light := range map[string]scene.PointLight{"inner radius": nanInner, "intensity": nanIntensity} {
		frame := planWithLights([]scene.PointLight{light})
		if frame.Commands[0].Lights.Count == 0 {
			continue
		}
		taken := frame.Lights[0]
		if taken.Inner != taken.Inner || taken.Color != taken.Color {
			test.Errorf("a light whose %s is NaN is taken by the crate as %+v", name, taken)
		}
	}
}

// A light whose colour is NaN, or whose colour times its intensity overflows to an infinity,
// lights nothing, and the lamp after it keeps its index and still lights the crate.
func TestALightWithANaNOrOverflowingColourLightsNothingAndKeepsTheOthers(test *testing.T) {
	notANumber := float32(math.NaN())
	for name, change := range map[string]func(*scene.PointLight){
		"a NaN red":           func(light *scene.PointLight) { light.Color[0] = notANumber },
		"an overflowing blue": func(light *scene.PointLight) { light.Color[2], light.Color[3] = math.MaxFloat32, 10 },
	} {
		odd := lamp(1.5, 0, 0, 2)
		change(&odd)
		crate := planWithLights([]scene.PointLight{odd, lamp(0, 1.5, 0, 2)}).Commands[0].Lights
		if crate.Count != 1 || crate.Indices[0] != 1 {
			test.Errorf("with %s, the crate takes %+v; want only the second lamp, at index 1", name, crate)
		}
	}
}
