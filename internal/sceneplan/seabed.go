package sceneplan

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// SeabedRegion is the box the seabed map sees from straight above: its projection (OpenGL clip
// space) and the heights at depth 0 and 1.
type SeabedRegion struct {
	ViewProjection graphics.Matrix
	Top, Bottom    float32
}

// SeabedPlan says whether the seabed map, the depth of the ground seen from above over the whole
// scene, must be drawn again this frame. The water shader reads it to know how deep the water is.
type SeabedPlan struct {
	Redraw    bool // the scene is new or its ground changed
	Available bool // there is ground to draw
	Region    SeabedRegion
	Casters   []Command // what to draw into the map, whole and without culling
}

// seabedPlanner keeps the seabed map's plan from frame to frame: the casters it was fitted to, the
// plan, and the lists the casters are sorted into, reused so planning makes no garbage. Another
// scene has other casters, so the scene itself need not be kept.
type seabedPlanner struct {
	fitted         fittedCasters // the casters the map was fitted to, at their versions
	plan           SeabedPlan
	ground, opaque []Command
}

// planFor decides whether the seabed map must be drawn again, and around what. Without water
// there is no seabed to draw: measuring the casters, every lit mesh when none is ground, again
// whenever one changes, would cost a scene of moving meshes most of a frame on a slow processor.
func (seabed *seabedPlanner) planFor(world *scene.Scene, commands []Command, boxes *meshBoxes) SeabedPlan {
	if world.Environment.Water == nil {
		seabed.forget()
		return SeabedPlan{}
	}
	casters := seabed.casters(commands)
	bounds, changed := seabed.fitted.refit(casters, (*casterMeasure)(boxes))
	if !changed {
		return SeabedPlan{Available: seabed.plan.Available, Region: seabed.plan.Region}
	}
	// no casters, or none with a vertex that is a number: a box of no size has no region
	seabed.plan = SeabedPlan{Available: !bounds.isEmpty()}
	if !seabed.plan.Available {
		return seabed.plan
	}
	seabed.plan.Region = fitSeabedRegion(bounds.minimum, bounds.maximum)
	plan := seabed.plan
	plan.Redraw, plan.Casters = true, casters
	return plan
}

// forget lets go of the last scene with water, once a scene without it is planned: nothing else
// would refill or clear the lists.
func (seabed *seabedPlanner) forget() {
	clear(seabed.ground)
	clear(seabed.opaque)
	seabed.fitted.forget()
	seabed.plan = SeabedPlan{}
	seabed.ground, seabed.opaque = seabed.ground[:0], seabed.opaque[:0]
}

// casters returns the walkable ground, or every opaque lit mesh when nothing is marked as ground,
// in the seabed's own lists: they hold until the next call.
func (seabed *seabedPlanner) casters(commands []Command) []Command {
	ground, opaque := seabed.ground[:0], seabed.opaque[:0]
	for _, command := range commands {
		if command.Transparent || command.Material.Kind != scene.LitKind {
			continue
		}
		opaque = append(opaque, command)
		if command.Node.Walkable() {
			ground = append(ground, command)
		}
	}
	clearTail(ground, len(seabed.ground))
	clearTail(opaque, len(seabed.opaque))
	seabed.ground, seabed.opaque = ground, opaque // kept for the next frame's lists
	if len(ground) > 0 {
		return ground
	}
	return opaque
}

// casterMeasure measures a seabed caster's box with the planner's mesh boxes (casterBounds).
type casterMeasure meshBoxes

func (boxes *casterMeasure) measure(command Command) box {
	return casterBounds(command, (*meshBoxes)(boxes))
}

// casterBounds returns the world box of one command's mesh: of every instance, when it has them.
// A place that is not finite (a NaN in a transform) is left out, as scene.Bounds leaves out such
// vertices: the map is fitted to the rest instead of to NaN.
func casterBounds(command Command, boxes *meshBoxes) box {
	meshBounds := boxes.of(command.Node.Mesh)
	if command.Node.Instances == nil {
		return finiteOrEmpty(meshBounds.transformed(command.World, 1))
	}
	result := emptyBox()
	for _, transform := range command.Node.Instances.Transforms {
		result.merge(finiteOrEmpty(meshBounds.transformed(command.World.Multiply(transform), 1)))
	}
	return result
}

// finiteOrEmpty returns a box, or an empty one when a corner of it is not a finite number.
func finiteOrEmpty(bounds box) box {
	for axis := range 3 {
		for _, value := range [2]float32{bounds.minimum[axis], bounds.maximum[axis]} {
			if !isFinite(value) {
				return emptyBox()
			}
		}
	}
	return bounds
}

// seabedMarginShare is the room left around the casters, as a share of their widest side.
const seabedMarginShare = 0.01

// smallestSeabedMargin is the least room left around the casters, in world units: what the share
// gives casters one unit wide, so only narrower ones change.
const smallestSeabedMargin = 0.01

// fitSeabedRegion looks straight down on the bounding box, with a small margin on every side.
func fitSeabedRegion(minimum, maximum graphics.Vector) SeabedRegion {
	// casters with no width (a pole, ground scaled to 0 as it pops in) would make a box with no
	// sides, and its projection NaN
	middle, side := scene.Footprint(minimum, maximum)
	margin := max(side*seabedMarginShare, smallestSeabedMargin)
	top, bottom := maximum[1]+margin, minimum[1]-margin
	centerX, centerZ := middle[0], middle[2]
	halfWidth := (maximum[0]-minimum[0])/2 + margin
	halfDepth := (maximum[2]-minimum[2])/2 + margin
	view := graphics.LookAt(graphics.Vector{centerX, top, centerZ, 1}, graphics.Vector{centerX, bottom, centerZ, 1}, graphics.Vector{0, 0, -1, 0})
	projection := graphics.OrthographicOpenGL(-halfWidth, halfWidth, -halfDepth, halfDepth, 0, top-bottom)
	return SeabedRegion{ViewProjection: projection.Multiply(view), Top: top, Bottom: bottom}
}
