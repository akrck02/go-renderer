package sceneplan

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// fittedCaster is a caster the seabed map was fitted to: its mesh and instances, at the versions
// they have once their marks are taken, where its node put it, and its world box then. A mesh
// still Dirty counts as the version its ClearDirty, after the plan, gives it: that frame's map
// already holds the change. A node's transform carries no mark, so the world matrix itself is kept.
type fittedCaster struct {
	node                          *scene.Node // which caster it is, wherever it is in the list
	mesh                          *scene.Mesh
	instances                     *scene.Instances
	meshVersion, instancesVersion uint64
	world                         graphics.Matrix
	bounds                        box
}

// fittedFor is a command as the seabed map compares it, its box not measured yet.
func fittedFor(command Command) fittedCaster {
	mesh, instances := command.Node.Mesh, command.Node.Instances
	caster := fittedCaster{node: command.Node, mesh: mesh, instances: instances, meshVersion: mesh.Version(), world: command.World}
	if mesh.Dirty {
		caster.meshVersion++
	}
	if instances != nil {
		caster.instancesVersion = instances.Version()
	}
	return caster
}

// holds tells whether a fitted caster is still the command's: the same mesh and instances at the
// same versions, with no mark pending, and in the same place. The world matrices are compared bit
// for bit: a NaN, never equal to itself under ==, is the same NaN it was, and must not fit the
// map again every frame.
func (caster *fittedCaster) holds(command Command) bool {
	mesh, instances := command.Node.Mesh, command.Node.Instances
	if mesh.Dirty || caster.mesh != mesh || caster.meshVersion != mesh.Version() || caster.instances != instances {
		return false
	}
	instancesVersion := uint64(0) // what fittedFor keeps for a node without instances
	if instances != nil {
		if instances.Dirty {
			return false
		}
		instancesVersion = instances.Version()
	}
	if caster.instancesVersion != instancesVersion {
		return false
	}
	for index := range caster.world {
		if math.Float32bits(caster.world[index]) != math.Float32bits(command.World[index]) {
			return false
		}
	}
	return true
}

// fittedCasters is a list of commands' boxes kept from frame to frame, at the versions and places
// they were measured at, so a frame measures again only the commands that changed or moved: the
// seabed map's casters, and every node for the scene's size.
type fittedCasters struct {
	fitted  []fittedCaster // the commands measured, at their versions
	earlier []fittedCaster // while refit rebuilds fitted, the ones it held from the first change on
}

// boxMeasure measures a command's box for refit. It is an interface, not a function: a measure
// that needs the planner's mesh boxes is the boxes themselves (casterMeasure), where a closure
// capturing them would be made on the heap at every frame by TinyGo, whose escape analysis keeps
// fewer closures on the stack than Go's.
type boxMeasure interface {
	measure(command Command) box
}

// refit keeps the commands' boxes, measuring again with measure those that changed or are new,
// and tells whether any changed, with the box round them all then (empty when none did). A
// command added or taken out ahead of others leaves theirs kept: they are looked for a few places
// on (lookAhead).
func (list *fittedCasters) refit(commands []Command, measure boxMeasure) (bounds box, changed bool) {
	fitted, kept := list.fitted, 0
	for ; kept < len(commands) && kept < len(fitted) && fitted[kept].node == commands[kept].Node; kept++ {
		if !fitted[kept].holds(commands[kept]) {
			fitted[kept], changed = measured(commands[kept], measure), true
		}
	}
	if kept < len(commands) || kept < len(fitted) {
		list.earlier = append(list.earlier[:0], fitted[kept:]...)
		fitted, next := fitted[:kept], 0
		for _, command := range commands[kept:] {
			caster, found := list.takeEarlier(command, &next)
			if !found {
				caster = measured(command, measure)
			}
			fitted = append(fitted, caster)
		}
		clearTail(fitted, kept+len(list.earlier))
		clear(list.earlier) // it must not keep commands taken out of the scene
		list.fitted, changed = fitted, true
	}
	bounds = emptyBox()
	if !changed {
		return bounds, false
	}
	for index := range list.fitted {
		bounds.merge(list.fitted[index].bounds)
	}
	return bounds, true
}

// forget lets go of every command kept.
func (list *fittedCasters) forget() {
	clear(list.fitted)
	list.fitted = list.fitted[:0]
}

// measured is a command as the list keeps it, its box measured.
func measured(command Command, measure boxMeasure) fittedCaster {
	caster := fittedFor(command)
	caster.bounds = measure.measure(command)
	return caster
}

// lookAhead is how many commands of the list before refit looks through for one: as many as may
// be added or taken out together ahead of it while it keeps its box.
const lookAhead = 8

// takeEarlier finds a command's entry among the next of the list before, by its node, from next
// on, and moves next past it: found when it still holds, so its box is kept.
func (list *fittedCasters) takeEarlier(command Command, next *int) (fittedCaster, bool) {
	last := min(len(list.earlier), *next+lookAhead)
	for index := *next; index < last; index++ {
		if list.earlier[index].node != command.Node {
			continue
		}
		*next = index + 1
		return list.earlier[index], list.earlier[index].holds(command)
	}
	return fittedCaster{}, false
}
