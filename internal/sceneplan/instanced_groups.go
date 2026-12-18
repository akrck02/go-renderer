package sceneplan

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// instancedGroups are what the planner keeps for its instanced nodes: each group's grid and
// selections (instancedDetail), the store their batches live in, and the selections of groups
// swept away, whose batches' handles the next new group takes over.
type instancedGroups struct {
	batches BatchStore
	details map[instancedKey]*instancedDetail
	// spareSelections are the selections of swept groups, by pass, with their batches' handles,
	// for the next new group to take over; those no group took by the next sweep are freed
	spareSelections [passCount][]*instanceSelection
}

// instancedKey names an instanced node's detail by its instances and its mesh: a glTF mesh of
// several primitives makes a node and a child per primitive that share one Instances, and with
// one grid per Instances the trunk's and the crown's would replace each other at every frame.
type instancedKey struct {
	instances *scene.Instances
	mesh      *scene.Mesh
}

// detailFor returns the grid of a node's instances, building it when they, their mesh or the
// mesh's box (meshBounds) changed: the cells' boxes are the instances' places grown by the mesh's
// box. A mesh edited in place (it or a simpler version marked Dirty) has its batches filled again
// too, though its box is the same: a recoloured field's merged copies take its new colours.
// generation is the mesh boxes' sweep the planner is in, and frame the frame it plans.
func (groups *instancedGroups) detailFor(node *scene.Node, meshBounds box, generation uint32, frame uint64) *instancedDetail {
	key := instancedKey{instances: node.Instances, mesh: node.Mesh}
	detail, found := groups.details[key]
	if !found {
		detail, found = groups.takeReplacedDetail(node.Instances, frame)
	}
	version := node.Instances.TakeChanges()
	if found && detail.mesh == node.Mesh && detail.meshBounds == meshBounds && sameLevels(detail.levels, node.Mesh) {
		changed, whole := node.Instances.ChangedSince(detail.version)
		if !whole {
			detail.seen, detail.version, detail.askedIn = generation, version, frame
			detail.applyChanges(groups.batches, node.Instances, changed, meshBounds)
			return detail
		}
	}
	if !found {
		detail = &instancedDetail{}
	}
	detail.rebuild(node, meshBounds, generation, version, frame)
	groups.details[key] = detail
	return detail
}

// rebuild builds a detail's grid anew for a node, in the storage of the one it held. Its
// selections go on with their batches' handles, so the store reuses its buffers instead of making
// new ones for every rebuild, and fill them again; a new group takes spare ones (selectionFor).
func (detail *instancedDetail) rebuild(node *scene.Node, meshBounds box, generation uint32, version, frame uint64) {
	if detail.grid == nil {
		detail.grid = &instanceGrid{}
	}
	detail.grid.rebuild(node.Instances, meshBounds)
	detail.mesh, detail.meshBounds, detail.levels = node.Mesh, meshBounds, levelEditsOf(detail.levels, node.Mesh)
	detail.seen, detail.version, detail.askedIn = generation, version, frame
	detail.worldCells = detail.worldCells[:0] // the cells changed: made again, in place
	for _, selections := range detail.selections {
		for _, selection := range selections {
			selection.forgetCells()
		}
	}
}

// selectionFor is the selection of a detail's pass that draws it at world in this frame: the one
// a command already took for world, else one no command took this frame, else a new one. A
// selection taken for another place would be filled again for this one, after the backend was
// handed its batches: a GPU that reads the buffers once the frame is encoded (Metal) would then
// draw this place's instances for both.
func (groups *instancedGroups) selectionFor(detail *instancedDetail, which Pass, world graphics.Matrix, frame uint64) *instanceSelection {
	var free *instanceSelection
	for _, selection := range detail.selections[which] {
		if selection.takenIn == frame && selection.takenFor == world {
			return selection
		}
		if selection.takenIn != frame && free == nil {
			free = selection
		}
	}
	if free == nil {
		free = groups.newSelection(which)
		free.forgetCells() // a spare one holds a swept group's cells
		detail.selections[which] = append(detail.selections[which], free)
	}
	free.takenIn, free.takenFor = frame, world
	return free
}

// takeReplacedDetail finds a detail of the same instances that no command asked for this frame,
// and takes it out of the groups: its node was given another mesh. Its batches go on with the
// new mesh's grid, as they did when the grids were kept by instances alone, so a program that
// gives a node a new mesh every frame does not make new GPU buffers every frame until a sweep.
func (groups *instancedGroups) takeReplacedDetail(instances *scene.Instances, frame uint64) (*instancedDetail, bool) {
	for key, detail := range groups.details {
		if key.instances == instances && detail.askedIn != frame {
			delete(groups.details, key)
			return detail, true
		}
	}
	return nil, false
}

// forgetUnseen drops the groups no frame asked for since the sweep of this generation, keeping
// their selections for the groups to come, and frees the spare selections no group took since
// the last sweep.
func (groups *instancedGroups) forgetUnseen(generation uint32) {
	groups.freeSpareSelections()
	for key, detail := range groups.details {
		if detail.seen != generation {
			groups.keepSpareSelections(detail)
			delete(groups.details, key)
		}
	}
}

// keepSpareSelections keeps a swept group's selections, with their batches' handles, for the next
// new group: without them, a group that leaves the view for a while and comes back would make
// new GPU buffers each time.
func (groups *instancedGroups) keepSpareSelections(detail *instancedDetail) {
	for which, selections := range detail.selections {
		for _, selection := range selections {
			selection.forgetBatchMeshes()
			groups.spareSelections[which] = append(groups.spareSelections[which], selection)
		}
	}
}

// newSelection is a selection for a new group in a pass: a spare one when a group was swept.
func (groups *instancedGroups) newSelection(which Pass) *instanceSelection {
	spares := groups.spareSelections[which]
	if len(spares) == 0 {
		return &instanceSelection{}
	}
	selection := spares[len(spares)-1]
	spares[len(spares)-1] = nil
	groups.spareSelections[which] = spares[:len(spares)-1]
	return selection
}

// freeSpareSelections frees the batches of the spare selections and lets the selections go.
func (groups *instancedGroups) freeSpareSelections() {
	for which, spares := range groups.spareSelections {
		for _, selection := range spares {
			forgetBatches(groups.batches, selection.batches)
		}
		clear(spares)
		groups.spareSelections[which] = spares[:0]
	}
}
