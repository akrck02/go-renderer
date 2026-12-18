package sceneplan

import (
	"math"
	"slices"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// MaxLightsPerDraw is how many point lights one draw takes at most: the nearest whose reach meets
// what it draws. Few enough for OpenGL ES 2's uniforms and a fixed loop in every shader; a scene
// with more lights still lights each part of it by its nearest ones, as Godot and Unity's forward
// renderers do.
const MaxLightsPerDraw = 4

// FrameLight is a scene's point light as the shaders take it: its position with the vertical scale,
// its colour times its intensity, and its radii.
type FrameLight struct {
	Position     graphics.Vector
	Color        graphics.Vector // linear, times the intensity
	Inner, Outer float32
}

// DrawLights are the lights a command takes: indices into the frame's Lights.
type DrawLights struct {
	Indices [MaxLightsPerDraw]uint16
	Count   int
}

// mostLights is how many of a scene's lights a frame takes; the rest are left out.
const mostLights = 1 << 16

// innerShareMost is the largest share of its outer radius a light's inner radius can be.
const innerShareMost = 0.999

// prepareLights lays out a scene's lights for the frame, in the planner's own list.
func (planner *Planner) prepareLights(world *scene.Scene) []FrameLight {
	lights := planner.lights[:0]
	for _, light := range world.Lights[:min(len(world.Lights), mostLights)] {
		position := light.Position
		position[1] *= planner.verticalScale
		intensity := light.Color[3]
		colour := graphics.Vector{light.Color[0] * intensity, light.Color[1] * intensity, light.Color[2] * intensity, 1}
		// the inner radius stays short of the outer one: a fade over no distance is undefined in GLSL
		inner, outer := min(max(light.Inner, 0), light.Outer*innerShareMost), light.Outer
		// a lamp switched off, or one that would take light away, lights nothing either, and must
		// not take a place among a draw's few from a lamp that is lit
		if intensity <= 0 || !isLight(colour, inner) {
			colour, inner, outer = graphics.Vector{}, 0, 0 // kept, so the lights after it keep their indices, but in no one's reach
		}
		lights = append(lights, FrameLight{Position: position, Color: colour, Inner: inner, Outer: outer})
	}
	planner.lights = lights
	return lights
}

// isLight says whether a light's colour (times its intensity) and inner radius are numbers the
// shaders can fade by. Go's min and max keep a NaN, so a NaN inner radius gets this far, and a NaN
// or infinite intensity makes the colour one; such a light lights nothing.
func isLight(colour graphics.Vector, inner float32) bool {
	return isFinite(colour[0]) && isFinite(colour[1]) && isFinite(colour[2]) && isFinite(inner)
}

// isFinite says whether a value is a number and not an infinity.
func isFinite(value float32) bool {
	return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0)
}

// nearestLights chooses the lights that reach a box of the world, the nearest when more do, and
// lists them by their index in the frame: a draw lit by the same lights lists them the same way
// however they move, so the 3DS, which keys its bakes on them, does not bake again for an order.
func nearestLights(lights []FrameLight, bounds box) DrawLights {
	var chosen DrawLights
	var distances [MaxLightsPerDraw]float32
	for index := range lights {
		light := &lights[index]
		distance := bounds.squaredDistanceTo(light.Position)
		if !inReach(distance, light.Outer) {
			continue
		}
		chosen.insert(uint16(index), distance, &distances)
	}
	slices.Sort(chosen.Indices[:chosen.Count])
	return chosen
}

// inReach says whether a light whose reach is outer meets something at a squared distance. The test
// is written so that a NaN, which every comparison fails, leaves the light out, and a reach that
// is not finite, which would fade by Inf/Inf in the shaders, does too.
func inReach(squaredDistance, outer float32) bool {
	return outer > 0 && outer <= math.MaxFloat32 && squaredDistance < outer*outer
}

// insert keeps a light among the chosen when it is nearer than one of them, the nearest first.
func (chosen *DrawLights) insert(index uint16, distance float32, distances *[MaxLightsPerDraw]float32) {
	place := chosen.Count
	for place > 0 && distances[place-1] > distance {
		place--
	}
	if place == MaxLightsPerDraw {
		return
	}
	last := min(chosen.Count, MaxLightsPerDraw-1)
	for move := last; move > place; move-- {
		chosen.Indices[move], distances[move] = chosen.Indices[move-1], distances[move-1]
	}
	chosen.Indices[place], distances[place] = index, distance
	chosen.Count = min(chosen.Count+1, MaxLightsPerDraw)
}

// squaredDistanceTo is the squared distance from the box to a point: 0 inside it.
func (bounds box) squaredDistanceTo(point graphics.Vector) float32 {
	total := float32(0)
	for axis := range 3 {
		outside := max(bounds.minimum[axis]-point[axis], 0, point[axis]-bounds.maximum[axis])
		total += outside * outside
	}
	return total
}

// lightsOfNode chooses the lights a node's mesh takes: those that reach its box, nearest first.
// Instances are measured by the box round all of them.
func (planner *Planner) lightsOfNode(node *scene.Node, transform graphics.Matrix) DrawLights {
	if len(planner.lights) == 0 {
		return DrawLights{}
	}
	bounds := planner.meshBoxes.of(node.Mesh)
	if node.Instances != nil {
		bounds = planner.instancedDetailFor(node).grid.bounds()
	}
	return nearestLights(planner.lights, bounds.transformed(transform, planner.verticalScale))
}
