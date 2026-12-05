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
	versions       uint64 // the casters' versions added up when the map was fitted (castersVersion)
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
	versions, dirty := castersVersion(casters)
	if seabed.world == world && !dirty && versions == seabed.versions {
		return SeabedPlan{Available: seabed.plan.Available, Region: seabed.plan.Region}
	}
	seabed.world, seabed.versions = world, versions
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
	seabed.world, seabed.plan = nil, SeabedPlan{}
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

// castersVersion adds up the versions of the casters' meshes and instances, and tells whether one
// is still marked Dirty: changed again after it was marked, it keeps the version it had. Versions
// only grow, so the sum changes when any of them changed, whichever renderer took its mark. The
// instances' marks are left for the backend's seabed pass (Metal's reads Dirty) and the main pass.
func castersVersion(commands []Command) (versions uint64, dirty bool) {
	for _, command := range commands {
		mesh, instances := command.Node.Mesh, command.Node.Instances
		versions += mesh.Version()
		dirty = dirty || mesh.Dirty
		if instances != nil {
			versions += instances.Version()
			dirty = dirty || instances.Dirty
		}
	}
	return versions, dirty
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

// fitSeabedRegion looks straight down on the bounding box, with a small margin on every side.
func fitSeabedRegion(minimum, maximum graphics.Vector) SeabedRegion {
	margin := max(maximum[0]-minimum[0], maximum[2]-minimum[2]) * 0.01
	top, bottom := maximum[1]+margin, minimum[1]-margin
	centerX, centerZ := (minimum[0]+maximum[0])/2, (minimum[2]+maximum[2])/2
	halfWidth := (maximum[0]-minimum[0])/2 + margin
	halfDepth := (maximum[2]-minimum[2])/2 + margin
	view := graphics.LookAt(graphics.Vector{centerX, top, centerZ, 1}, graphics.Vector{centerX, bottom, centerZ, 1}, graphics.Vector{0, 0, -1, 0})
	projection := graphics.OrthographicOpenGL(-halfWidth, halfWidth, -halfDepth, halfDepth, 0, top-bottom)
	return SeabedRegion{ViewProjection: projection.Multiply(view), Top: top, Bottom: bottom}
}
