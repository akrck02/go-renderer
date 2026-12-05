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

// seabedPlanner keeps the seabed map's plan from frame to frame: the scene it was fitted to, the
// plan, and the lists the casters are sorted into, reused so planning makes no garbage.
type seabedPlanner struct {
	world          *scene.Scene
	fitted         []casterVersion // the casters the map was fitted to, at their versions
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
	seabed.rememberCasters(casters)
	seabed.plan = SeabedPlan{Available: len(casters) > 0}
	if !seabed.plan.Available {
		return seabed.plan
	}
	seabed.plan.Region = fitSeabedRegion(boundsOfCommands(casters, boxes))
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
// versions they have once their marks are taken, and where its node put it. A mesh still Dirty
// counts as the version its ClearDirty, after the plan, gives it: that frame's map already holds
// the change. A node's transform carries no mark, so the world matrix itself is kept.
type casterVersion struct {
	mesh                          *scene.Mesh
	instances                     *scene.Instances
	meshVersion, instancesVersion uint64
	world                         graphics.Matrix
}

// versionOf is a caster as the seabed map compares it.
func versionOf(command Command) casterVersion {
	mesh, instances := command.Node.Mesh, command.Node.Instances
	caster := casterVersion{mesh: mesh, instances: instances, meshVersion: mesh.Version(), world: command.World}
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
		instances := command.Node.Instances
		if command.Node.Mesh.Dirty || (instances != nil && instances.Dirty) || versionOf(command) != seabed.fitted[index] {
			return true
		}
	}
	return false
}

// rememberCasters keeps the casters the map is fitted to, in the seabed's own list.
func (seabed *seabedPlanner) rememberCasters(casters []Command) {
	fitted := seabed.fitted[:0]
	for _, command := range casters {
		fitted = append(fitted, versionOf(command))
	}
	clearTail(fitted, len(seabed.fitted))
	seabed.fitted = fitted
}

// boundsOfCommands returns the world box of the commands' meshes: every instance's whole mesh at
// its place, not only its origin, so the edges of instanced ground tiles are inside the map.
func boundsOfCommands(commands []Command, boxes *meshBoxes) (minimum, maximum graphics.Vector) {
	result := emptyBox()
	for _, command := range commands {
		meshBounds := boxes.of(command.Node.Mesh)
		if command.Node.Instances == nil {
			result.merge(meshBounds.transformed(command.World, 1))
			continue
		}
		for _, transform := range command.Node.Instances.Transforms {
			result.merge(meshBounds.transformed(command.World.Multiply(transform), 1))
		}
	}
	return result.minimum, result.maximum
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
