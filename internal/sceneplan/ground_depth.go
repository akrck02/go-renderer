package sceneplan

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// GroundDepthRegion is the box the ground depth map sees from straight above: its projection
// (OpenGL clip space) and the heights at depth 0 and 1.
type GroundDepthRegion struct {
	ViewProjection graphics.Matrix
	Top, Bottom    float32
}

// GroundDepthPlan says whether the ground depth map, the depth of the ground seen from above over
// the whole scene, must be drawn again this frame. A surface whose shading reads the ground's
// depth (scene.Shading.ReadsGroundDepth) learns from it how far below it the ground lies: how
// deep water is, how far lava has sunk.
type GroundDepthPlan struct {
	Redraw    bool // the scene is new or its ground changed
	Available bool // there is ground to draw
	Region    GroundDepthRegion
	Casters   []Command // what to draw into the map, whole and without culling
}

// groundDepthPlanner keeps the ground depth map's plan from frame to frame: the casters it was
// fitted to, the plan, and the lists the casters are sorted into, reused so planning makes no
// garbage. Another scene has other casters, so the scene itself need not be kept.
type groundDepthPlanner struct {
	fitted         fittedCasters // the casters the map was fitted to, at their versions
	plan           GroundDepthPlan
	ground, opaque []Command
}

// planFor decides whether the ground depth map must be drawn again, and around what. Without a
// surface that reads it there is no map to draw: measuring the casters, every lit mesh when none
// is ground, again whenever one changes, would cost a scene of moving meshes most of a frame on a
// slow processor.
func (groundDepth *groundDepthPlanner) planFor(world *scene.Scene, commands []Command, boxes *meshBoxes) GroundDepthPlan {
	if !readsGroundDepth(world, commands) {
		groundDepth.forget()
		return GroundDepthPlan{}
	}
	casters := groundDepth.casters(commands)
	bounds, changed := groundDepth.fitted.refit(casters, (*casterMeasure)(boxes))
	if !changed {
		return GroundDepthPlan{Available: groundDepth.plan.Available, Region: groundDepth.plan.Region}
	}
	// no casters, or none with a vertex that is a number: a box of no size has no region
	groundDepth.plan = GroundDepthPlan{Available: !bounds.isEmpty()}
	if !groundDepth.plan.Available {
		return groundDepth.plan
	}
	groundDepth.plan.Region = fitGroundDepthRegion(bounds.minimum, bounds.maximum)
	plan := groundDepth.plan
	plan.Redraw, plan.Casters = true, casters
	return plan
}

// readsGroundDepth tells whether a frame has a surface that reads the ground's depth: a material
// whose shading asks for it, or the environment's water.
func readsGroundDepth(world *scene.Scene, commands []Command) bool {
	// TODO(akrck02): the environment's water asks until the water package's shadings replace it
	// (proposal 7, T14).
	if world.Environment.Water != nil {
		return true
	}
	for _, command := range commands {
		if command.Material.ReadsGroundDepth() {
			return true
		}
	}
	return false
}

// forget lets go of the last scene that read the ground's depth, once a scene without one is
// planned: nothing else would refill or clear the lists.
func (groundDepth *groundDepthPlanner) forget() {
	clear(groundDepth.ground)
	clear(groundDepth.opaque)
	groundDepth.fitted.forget()
	groundDepth.plan = GroundDepthPlan{}
	groundDepth.ground, groundDepth.opaque = groundDepth.ground[:0], groundDepth.opaque[:0]
}

// casters returns the walkable ground, or every opaque lit mesh when nothing is marked as ground,
// in the ground depth planner's own lists: they hold until the next call. A surface that reads
// the ground's depth is not ground: drawn into the map, it would find itself there. Nor is a node
// that follows the camera, which would cover the whole map.
func (groundDepth *groundDepthPlanner) casters(commands []Command) []Command {
	ground, opaque := groundDepth.ground[:0], groundDepth.opaque[:0]
	for _, command := range commands {
		if command.Transparent || command.Material.Kind != scene.LitKind || command.Material.ReadsGroundDepth() ||
			command.Node.FollowsCamera {
			continue
		}
		opaque = append(opaque, command)
		if command.Node.Walkable() {
			ground = append(ground, command)
		}
	}
	clearTail(ground, len(groundDepth.ground))
	clearTail(opaque, len(groundDepth.opaque))
	groundDepth.ground, groundDepth.opaque = ground, opaque // kept for the next frame's lists
	if len(ground) > 0 {
		return ground
	}
	return opaque
}

// casterMeasure measures a ground depth caster's box with the planner's mesh boxes (casterBounds).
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

// groundDepthMarginShare is the room left around the casters, as a share of their widest side.
const groundDepthMarginShare = 0.01

// smallestGroundDepthMargin is the least room left around the casters, in world units: what the share
// gives casters one unit wide, so only narrower ones change.
const smallestGroundDepthMargin = 0.01

// fitGroundDepthRegion looks straight down on the bounding box, with a small margin on every side.
func fitGroundDepthRegion(minimum, maximum graphics.Vector) GroundDepthRegion {
	// casters with no width (a pole, ground scaled to 0 as it pops in) would make a box with no
	// sides, and its projection NaN
	middle, side := scene.Footprint(minimum, maximum)
	margin := max(side*groundDepthMarginShare, smallestGroundDepthMargin)
	top, bottom := maximum[1]+margin, minimum[1]-margin
	centerX, centerZ := middle[0], middle[2]
	halfWidth := (maximum[0]-minimum[0])/2 + margin
	halfDepth := (maximum[2]-minimum[2])/2 + margin
	view := graphics.LookAt(graphics.Vector{centerX, top, centerZ, 1}, graphics.Vector{centerX, bottom, centerZ, 1}, graphics.Vector{0, 0, -1, 0})
	projection := graphics.OrthographicOpenGL(-halfWidth, halfWidth, -halfDepth, halfDepth, 0, top-bottom)
	return GroundDepthRegion{ViewProjection: projection.Multiply(view), Top: top, Bottom: bottom}
}
