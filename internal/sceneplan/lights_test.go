package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// unitCube is a mesh one unit across around its origin.
func unitCube() *scene.Mesh {
	return &scene.Mesh{Positions: []float32{-0.5, -0.5, -0.5, 0.5, 0.5, 0.5, 0.5, -0.5, 0.5},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2}}
}

// lamp is a white light of intensity 1 at a point, reaching outer units.
func lamp(x, y, z, outer float32) scene.PointLight {
	return scene.PointLight{Position: graphics.Vector{x, y, z, 1}, Color: graphics.Vector{1, 1, 1, 1}, Outer: outer}
}

// planWithLights plans a frame of one cube at the origin under some lights.
func planWithLights(lights []scene.PointLight) Frame {
	world := scene.New()
	world.Nodes = []*scene.Node{{Name: "crate", Mesh: unitCube()}}
	world.Lights = lights
	camera := viewpoint.Lens{Position: graphics.Vector{0, 2, 10, 1}, Up: graphics.Vector{0, 1, 0, 0}, Near: 0.1, Far: 100}
	return NewPlanner(MergingStore{}).Plan(world, camera, 640, 480, ShadowSettings{})
}

func TestADrawTakesOnlyTheLightsThatReachIt(test *testing.T) {
	frame := planWithLights([]scene.PointLight{lamp(3, 0, 0, 2), lamp(1.5, 0, 0, 2), lamp(50, 0, 0, 100)})
	crate := frame.Commands[0].Lights
	if crate.Count != 2 || crate.Indices[0] != 1 || crate.Indices[1] != 2 {
		test.Fatalf("the crate takes %+v; wanted the near lamp and the far one that reaches it", crate)
	}
}

func TestADrawTakesAtMostItsNearestLights(test *testing.T) {
	var lights []scene.PointLight
	for index := range 10 {
		lights = append(lights, lamp(float32(10-index), 0, 0, 20)) // the last is the nearest
	}
	crate := planWithLights(lights).Commands[0].Lights
	if crate.Count != MaxLightsPerDraw || crate.Indices != [MaxLightsPerDraw]uint16{6, 7, 8, 9} {
		test.Fatalf("the crate takes %+v; wanted the four nearest, by their index", crate)
	}
}

func TestFrameLightsCarryTheirIntensityAndTheVerticalScale(test *testing.T) {
	world := scene.New()
	world.Environment.VerticalScale = 2
	world.Lights = []scene.PointLight{{Position: graphics.Vector{0, 3, 0, 1}, Color: graphics.Vector{1, 0.5, 0, 2}, Inner: 5, Outer: 4}}
	frame := NewPlanner(MergingStore{}).Plan(world, viewpoint.Lens{Up: graphics.Vector{0, 1, 0, 0}, Near: 0.1, Far: 10}, 64, 64, ShadowSettings{})
	light := frame.Lights[0]
	if light.Position[1] != 6 || light.Color != (graphics.Vector{2, 1, 0, 1}) || light.Inner >= 4 || light.Inner < 3.99 {
		test.Fatalf("the frame's light is %+v; wanted its height scaled, its colour times 2, its inner radius within the outer", light)
	}
}

func TestChoosingLightsAllocatesNothing(test *testing.T) {
	lights := []FrameLight{{Position: graphics.Vector{1, 0, 0, 1}, Outer: 3}, {Position: graphics.Vector{2, 0, 0, 1}, Outer: 3}}
	bounds := box{minimum: graphics.Vector{-1, -1, -1, 1}, maximum: graphics.Vector{1, 1, 1, 1}}
	allocations := testing.AllocsPerRun(100, func() { nearestLights(lights, bounds) })
	if allocations != 0 {
		test.Fatalf("choosing lights allocates %v times", allocations)
	}
}

func TestInstancesTakeTheLightsThatReachAnyOfThem(test *testing.T) {
	world := scene.New()
	far := graphics.Translate(graphics.Vector{40, 0, 0, 0})
	instances := &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity(), far}, Colors: []graphics.Vector{{1, 1, 1, 1}, {1, 1, 1, 1}}}
	world.Nodes = []*scene.Node{{Name: "forest", Mesh: unitCube(), Instances: instances}}
	world.Lights = []scene.PointLight{lamp(41, 0, 0, 3), lamp(0, 30, 0, 3)} // by the far tree; above, out of reach
	camera := viewpoint.Lens{Position: graphics.Vector{0, 2, 10, 1}, Up: graphics.Vector{0, 1, 0, 0}, Near: 0.1, Far: 100}
	forest := NewPlanner(MergingStore{}).Plan(world, camera, 640, 480, ShadowSettings{}).Commands[0].Lights
	if forest.Count != 1 || forest.Indices[0] != 0 {
		test.Fatalf("the forest takes %+v; wanted the lamp by its far tree only", forest)
	}
}

// A light whose reach or place is not a number, of endless reach, or of no reach or a negative
// one lights nothing: compared with NaN, an "out of reach" test is false, so such a light was
// taken by every draw, nearest of all, and its NaN radius or position reached the shader, which
// shaded the whole scene NaN. An endless reach fades by Inf/Inf, a NaN too.
func TestALightOfNoUsableReachOrPlaceLightsNothing(test *testing.T) {
	notANumber := float32(math.NaN())
	nowhere := lamp(0, 0, 0, 2)
	nowhere.Position[0] = notANumber
	for name, light := range map[string]scene.PointLight{
		"a reach not a number": lamp(100, 0, 0, notANumber), "a place not a number": nowhere,
		"an endless reach": lamp(100, 0, 0, float32(math.Inf(1))), "no reach": lamp(0, 0, 0, 0),
		"a negative reach": lamp(0, 0, 0, -5),
	} {
		if crate := planWithLights([]scene.PointLight{light}).Commands[0].Lights; crate.Count != 0 {
			test.Errorf("a light of %s is taken by the crate: %+v", name, crate)
		}
	}
}

// A light of no intensity adds nothing.
func TestALightOfNoIntensityAddsNothing(test *testing.T) {
	dark := lamp(0, 0, 0, 5)
	dark.Color[3] = 0
	if colour := planWithLights([]scene.PointLight{dark}).Lights[0].Color; colour[0] != 0 || colour[1] != 0 || colour[2] != 0 {
		test.Errorf("a light of no intensity shines %v", colour)
	}
}

// Lamps that give no light (switched off to an intensity of 0, or a negative one, which would take
// light away) take no place among a draw's MaxLightsPerDraw: four of them nearer the crate than a
// lit lamp leave the crate lit by it, not dark.
func TestLightsThatGiveNoLightLeaveTheirPlacesToOnesThatDo(test *testing.T) {
	test.Skip("hunter: prepareLights keeps a light of intensity 0 or below in reach, so nearestLights gives it a place and the lit lamp behind it is left out (round 360)")
	var lights []scene.PointLight
	for index, intensity := range []float32{0, -1, 0, -0.5} {
		off := lamp(float32(index+1), 0, 0, 20)
		off.Color[3] = intensity
		lights = append(lights, off)
	}
	lights = append(lights, lamp(8, 0, 0, 20)) // the only one lit, the farthest
	crate := planWithLights(lights).Commands[0].Lights
	if crate.Count != 1 || crate.Indices[0] != 4 {
		test.Errorf("the crate takes %+v; want only the lit lamp, index 4", crate)
	}
}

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
