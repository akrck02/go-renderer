package sceneplan

import (
	"math"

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

// seabedPlanner keeps the seabed map's plan from frame to frame: the scene it was fitted to, the
// plan, and the lists the casters are sorted into, reused so planning makes no garbage.
type seabedPlanner struct {
	world          *scene.Scene
	fitted         []fittedCaster // the casters the map was fitted to, at their versions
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
	if seabed.world == world && !seabed.castersChanged(casters) {
		return SeabedPlan{Available: seabed.plan.Available, Region: seabed.plan.Region}
	}
	seabed.world = world
	bounds := seabed.refit(casters, boxes)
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
// would refill or clear the lists, and the scene itself, kept to tell when to fit again.
func (seabed *seabedPlanner) forget() {
	if seabed.world == nil {
		return
	}
	clear(seabed.ground)
	clear(seabed.opaque)
	clear(seabed.fitted)
	seabed.world, seabed.plan = nil, SeabedPlan{}
	seabed.ground, seabed.opaque, seabed.fitted = seabed.ground[:0], seabed.opaque[:0], seabed.fitted[:0]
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
		if command.Node.Mesh.Ground {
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

// casterVersion is one caster the seabed map was fitted to: its mesh and instances, at the
// versions they have once their marks are taken. A mesh still Dirty counts as the version its
// ClearDirty, after the plan, gives it: that frame's map already holds the change.
type casterVersion struct {
	mesh                          *scene.Mesh
	instances                     *scene.Instances
	meshVersion, instancesVersion uint64
}

// versionOf is a caster as the seabed map compares it.
func versionOf(command Command) casterVersion {
	mesh, instances := command.Node.Mesh, command.Node.Instances
	caster := casterVersion{mesh: mesh, instances: instances, meshVersion: mesh.Version()}
	if mesh.Dirty {
		caster.meshVersion++
	}
	if instances != nil {
		caster.instancesVersion = instances.Version()
	}
	return caster
}

// castersChanged tells whether the casters are not those the map was fitted to: one came, went or
// moved, one moved on to another version, whichever renderer took its mark, or one is still
// marked Dirty (changed again after it was marked, it keeps the version it had).
func (seabed *seabedPlanner) castersChanged(casters []Command) bool {
	if len(casters) != len(seabed.fitted) {
		return true
	}
	for index, command := range casters {
		if !seabed.fitted[index].holds(command) {
			return true
		}
	}
	return false
}

// fittedCaster is a caster the seabed map was fitted to, where its node put it, and its world
// box then. A node's transform carries no mark, so the world matrix itself is kept.
type fittedCaster struct {
	casterVersion
	world  graphics.Matrix
	bounds box
}

// holds tells whether a fitted caster is still the command's: the same, unmoved, at the same
// versions, and with no mark pending.
func (fitted fittedCaster) holds(command Command) bool {
	instances := command.Node.Instances
	pending := command.Node.Mesh.Dirty || (instances != nil && instances.Dirty)
	return !pending && fitted.casterVersion == versionOf(command) && sameBits(fitted.world, command.World)
}

// sameBits tells whether two matrices hold the same numbers, bit for bit: a NaN, never equal to
// itself under ==, is the same NaN it was, and must not fit the map again every frame.
func sameBits(first, second graphics.Matrix) bool {
	for index := range first {
		if math.Float32bits(first[index]) != math.Float32bits(second[index]) {
			return false
		}
	}
	return true
}

// refit keeps the casters the map is fitted to, in the seabed's own list, and returns the box
// that holds them all. A caster still the one at its place in the list keeps its box; only the
// others are measured again, which for a forest means every one of its instances. The union of
// the boxes is the box a full fit gives: a minimum and a maximum do not depend on the order.
func (seabed *seabedPlanner) refit(casters []Command, boxes *meshBoxes) box {
	previous := seabed.fitted
	fitted, result := seabed.fitted[:0], emptyBox()
	for index, command := range casters {
		// read before the append below writes this index
		caster := fittedCaster{casterVersion: versionOf(command), world: command.World}
		if index < len(previous) && previous[index].holds(command) {
			caster.bounds = previous[index].bounds
		} else {
			caster.bounds = casterBounds(command, boxes)
		}
		fitted = append(fitted, caster)
		result.merge(caster.bounds)
	}
	clearTail(fitted, len(previous))
	seabed.fitted = fitted
	return result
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
	for axis := 0; axis < 3; axis++ {
		for _, value := range [2]float32{bounds.minimum[axis], bounds.maximum[axis]} {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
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
	margin := max(max(maximum[0]-minimum[0], maximum[2]-minimum[2])*seabedMarginShare, smallestSeabedMargin)
	top, bottom := maximum[1]+margin, minimum[1]-margin
	centerX, centerZ := (minimum[0]+maximum[0])/2, (minimum[2]+maximum[2])/2
	halfWidth := (maximum[0]-minimum[0])/2 + margin
	halfDepth := (maximum[2]-minimum[2])/2 + margin
	view := graphics.LookAt(graphics.Vector{centerX, top, centerZ, 1}, graphics.Vector{centerX, bottom, centerZ, 1}, graphics.Vector{0, 0, -1, 0})
	projection := graphics.OrthographicOpenGL(-halfWidth, halfWidth, -halfDepth, halfDepth, 0, top-bottom)
	return SeabedRegion{ViewProjection: projection.Multiply(view), Top: top, Bottom: bottom}
}
