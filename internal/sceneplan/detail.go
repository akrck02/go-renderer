package sceneplan

import (
	"math"
	"slices"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Pass identifies the passes that choose their own visible parts and levels of detail.
type Pass int

// The passes: the main one, seen from the camera, and the shadow map's.
const (
	MainPass Pass = iota
	ShadowPass
	passCount
)

// shadowLevelBias makes casters one level of detail coarser than what the camera sees: a shadow
// shows an outline, and the shadow pass covers more than the view (what is behind the camera too).
const shadowLevelBias = 1

// BatchStore keeps the GPU buffers of instance batches for a backend. The planner decides which
// instances go in each batch; the store holds them where the GPU reads them.
type BatchStore interface {
	// FillBatch puts packed instances (FloatsPerInstance values each) in a batch drawn with mesh,
	// a version of the instanced mesh, and returns the batch. handle is the batch it had for this
	// level before (nil the first time); the store may reuse it or make a new one.
	FillBatch(handle any, mesh *scene.Mesh, packed []float32) any
	// RewriteInstances replaces instances of a batch, starting at position (counted in instances).
	RewriteInstances(handle any, position int, packed []float32)
}

// Batch is one draw call of an instanced node: a version of its mesh and the instances drawn with it.
type Batch struct {
	Mesh   *scene.Mesh
	Count  int
	Handle any // what the backend's BatchStore returned
}

// counter adds up what a pass draws.
type counter struct {
	drawCalls, triangles, instances int
}

// Count records a draw call of a mesh in a pass, with this many instances (0 for a single copy).
func (planner *Planner) Count(which Pass, mesh *scene.Mesh, instances int) {
	counter := &planner.counters[which]
	counter.drawCalls++
	perCopy := ElementCount(mesh) / 3
	if instances == 0 {
		counter.triangles += perCopy
		return
	}
	counter.triangles += perCopy * instances
	counter.instances += instances
}

// instancedKey names an instanced node's detail by its instances and its mesh: a glTF mesh of
// several primitives makes a node and a child per primitive that share one Instances, and with
// one grid per Instances the trunk's and the crown's would replace each other at every frame.
type instancedKey struct {
	instances *scene.Instances
	mesh      *scene.Mesh
}

// instancedDetail is what the planner keeps for an instanced node: its grid and, per pass, the
// cells it chose and their batches.
type instancedDetail struct {
	grid       *instanceGrid
	mesh       *scene.Mesh
	meshBounds box         // the mesh's box the grid was built for
	levels     []levelEdit // the mesh's simpler versions and the edits the batches were filled with
	seen       uint32      // the mesh boxes' generation that last asked for it; see forgetWhatFramesNoLongerMeet
	askedIn    uint64      // the planner's frame that last asked for it
	version    uint64      // the instances' version applied (scene.Instances.TakeChanges)
	selections [passCount]*instanceSelection
	// the cells' boxes in world units, for the world matrix and vertical scale they were made for:
	// the same every frame unless the node moves or the relief's exaggeration changes
	worldCells      []worldCell
	worldCellsFor   graphics.Matrix
	worldCellsScale float32
}

// worldCell is a grid cell in world units: its box, grown a little as the instances sway, and the
// size of its largest instance, which chooses its level of detail.
type worldCell struct {
	bounds  box
	largest float32
}

// instanceSelection holds the visible cells of one pass, grouped by level of detail, and one batch
// per level. Batches are filled again only when their cells change. The batches are a slice of
// their own because the backends draw them as they are.
type instanceSelection struct {
	levels  []levelCells
	batches []Batch
	staging []float32
	stale   bool // the batches hold another grid's instances: every level is filled again
}

// levelCells are one level of detail's cells in a pass: those visible at that level this frame,
// those its batch was last filled with, and where each of those starts in the batch.
type levelCells struct {
	visible []int
	inBatch []int
	offsets map[int]int // in instances
}

// MeshToDraw returns the version of a single (not instanced) mesh to draw from a viewpoint, at the
// level of detail its apparent size calls for, and false when it is outside the view.
func (planner *Planner) MeshToDraw(command Command, view Viewpoint) (*scene.Mesh, bool) {
	mesh := command.Node.Mesh
	worldBounds := planner.meshBoxes.of(mesh).transformed(command.World, planner.verticalScale)
	if !view.volume.containsBox(worldBounds) {
		return nil, false
	}
	apparent := view.apparentSize(worldBounds.diagonal(), worldBounds.distanceTo(view.eye))
	level := coarserLevel(mesh, mesh.LevelForScreenSize(apparent), view.levelBias)
	return mesh.Level(level), true
}

func coarserLevel(mesh *scene.Mesh, level, bias int) int {
	return min(level+bias, mesh.LevelCount()-1)
}

// InstanceBatches returns the batches to draw for an instanced node from a viewpoint: its visible
// cells, one batch per level of detail. Batches whose cells changed are filled again through the
// planner's BatchStore.
func (planner *Planner) InstanceBatches(command Command, view Viewpoint, which Pass) []Batch {
	detail := planner.instancedDetailFor(command.Node)
	selection := detail.selections[which]
	selection.choose(planner.batches, detail, command.World, planner.verticalScale, view)
	return selection.batches
}

// instancedDetailFor returns the grid of a node's instances, building it when they, their mesh or
// the mesh's box changed: the cells' boxes are the instances' places grown by the mesh's box. A
// mesh edited in place (it or a simpler version marked Dirty) has its batches filled again too,
// though its box is the same: a recoloured field's merged copies take its new colours.
func (planner *Planner) instancedDetailFor(node *scene.Node) *instancedDetail {
	key := instancedKey{instances: node.Instances, mesh: node.Mesh}
	detail, found := planner.instancedDetails[key]
	if !found {
		detail, found = planner.takeReplacedDetail(node.Instances)
	}
	meshBounds := planner.meshBoxes.of(node.Mesh)
	version := node.Instances.TakeChanges()
	if found && detail.mesh == node.Mesh && detail.meshBounds == meshBounds && sameLevels(detail.levels, node.Mesh) {
		changed, whole := node.Instances.ChangedSince(detail.version)
		if !whole {
			detail.seen, detail.version, detail.askedIn = planner.meshBoxes.generation, version, planner.frameNumber
			detail.applyChanges(planner.batches, node.Instances, changed, meshBounds)
			return detail
		}
	}
	previous := detail
	grid := buildInstanceGrid(node.Instances, meshBounds)
	detail = &instancedDetail{grid: grid, mesh: node.Mesh, meshBounds: meshBounds, levels: levelEditsOf(node.Mesh),
		seen: planner.meshBoxes.generation, version: version, askedIn: planner.frameNumber}
	for which := range detail.selections {
		// the batches go on with their handles, so the store reuses its buffers instead of
		// making new ones for every rebuild, or for every group that comes back after a sweep
		var selection *instanceSelection
		if found {
			selection = previous.selections[which]
		} else {
			selection = planner.newSelection(Pass(which))
		}
		selection.forgetCells()
		detail.selections[which] = selection
	}
	planner.instancedDetails[key] = detail
	return detail
}

// takeReplacedDetail finds a detail of the same instances that no command asked for this frame,
// and takes it out of the planner: its node was given another mesh. Its batches go on with the
// new mesh's grid, as they did when the grids were kept by instances alone, so a program that
// gives a node a new mesh every frame does not make new GPU buffers every frame until a sweep.
func (planner *Planner) takeReplacedDetail(instances *scene.Instances) (*instancedDetail, bool) {
	for key, detail := range planner.instancedDetails {
		if key.instances == instances && detail.askedIn != planner.frameNumber {
			delete(planner.instancedDetails, key)
			return detail, true
		}
	}
	return nil, false
}

// levelEdit is one level of a mesh (the mesh itself, or a simpler version: a mesh of its own that
// a program recolours and marks Dirty with it) and which edit of it was drawn.
type levelEdit struct {
	mesh *scene.Mesh
	edit uint64
}

// levelEditsOf is every level of a mesh, at the edit it is at now.
func levelEditsOf(mesh *scene.Mesh) []levelEdit {
	levels := make([]levelEdit, mesh.LevelCount())
	for index := range levels {
		level := mesh.Level(index)
		levels[index] = levelEdit{mesh: level, edit: editOf(level)}
	}
	return levels
}

// sameLevels tells whether a mesh's levels are still the ones kept, each at the same edit: a
// simpler version swapped for another mesh, or edited, is not.
func sameLevels(kept []levelEdit, mesh *scene.Mesh) bool {
	if len(kept) != mesh.LevelCount() {
		return false
	}
	for index, each := range kept {
		level := mesh.Level(index)
		if each.mesh != level || each.edit != editOf(level) {
			return false
		}
	}
	return true
}

// editOf is which edit of a mesh it is: its version, counting a Dirty mark not yet cleared as the
// version clearing it gives, as the seabed counts it (fittedFor).
func editOf(mesh *scene.Mesh) uint64 {
	if mesh == nil {
		return 0 // a simpler version left empty, drawn as nothing
	}
	if mesh.Dirty {
		return mesh.Version() + 1
	}
	return mesh.Version()
}

// applyChanges updates the instances a simulation marked as changed, in the grid and in the
// batches that hold them, rewriting only their part of each batch.
func (detail *instancedDetail) applyChanges(store BatchStore, instances *scene.Instances, changed []int, meshBounds box) {
	for _, instance := range changed {
		if instance < 0 || instance >= len(detail.grid.slots) {
			continue
		}
		cell := detail.grid.updateInstance(instances, instance, meshBounds)
		detail.worldCells = nil // a cell's box may have changed
		for _, selection := range detail.selections {
			selection.rewriteInstance(store, detail.grid, instance, cell)
		}
	}
}

// forgetCells drops the cells chosen from a grid built before, keeping the batches' handles: until
// the pass chooses again, no instance is rewritten into them, and then every level is filled again.
func (selection *instanceSelection) forgetCells() {
	selection.stale = true
	for level := range selection.levels {
		selection.levels[level].offsets = nil
	}
}

// forgetBatchMeshes lets go of the meshes the batches were drawn with, keeping their handles, for
// a selection kept spare: until a group takes it over, it must not keep a swept group's meshes.
func (selection *instanceSelection) forgetBatchMeshes() {
	selection.forgetCells()
	for level := range selection.batches {
		batch := &selection.batches[level]
		batch.Mesh, batch.Count = nil, 0
		if merged, isMerged := batch.Handle.(*MergedBatch); isMerged {
			merged.forgetMesh()
		}
	}
}

// rewriteInstance rewrites one instance in the batch of the level that holds its cell, if any.
func (selection *instanceSelection) rewriteInstance(store BatchStore, grid *instanceGrid, instance, cell int) {
	for level, cells := range selection.levels {
		start, chosen := cells.offsets[cell]
		batch := selection.batches[level]
		if !chosen || batch.Handle == nil {
			continue
		}
		slot := grid.slots[instance]
		position := start + slot - grid.cells[cell].first
		store.RewriteInstances(batch.Handle, position, grid.packed[slot*FloatsPerInstance:(slot+1)*FloatsPerInstance])
	}
}

// choose picks the visible cells and their levels, and fills the batches that changed.
func (selection *instanceSelection) choose(store BatchStore, detail *instancedDetail, world graphics.Matrix, verticalScale float32, view Viewpoint) {
	levels := detail.mesh.LevelCount()
	selection.resetLevels(levels)
	for index, cell := range detail.cellsInWorld(world, verticalScale) {
		if !view.volume.containsBox(cell.bounds) {
			continue
		}
		apparent := view.apparentSize(cell.largest, cell.bounds.distanceTo(view.eye))
		level := coarserLevel(detail.mesh, detail.mesh.LevelForScreenSize(apparent), view.levelBias)
		selection.levels[level].visible = append(selection.levels[level].visible, index)
	}
	for level := 0; level < levels; level++ {
		cells := selection.levels[level]
		if selection.stale || !slices.Equal(cells.visible, cells.inBatch) || selection.batches[level].Handle == nil {
			selection.fill(store, detail, level)
		}
	}
	selection.stale = false
}

// cellsInWorld are the grid's cells in world units, made again only when the node moves or the
// exaggeration changes.
func (detail *instancedDetail) cellsInWorld(world graphics.Matrix, verticalScale float32) []worldCell {
	if detail.worldCells != nil && detail.worldCellsFor == world && detail.worldCellsScale == verticalScale {
		return detail.worldCells
	}
	worldScale := largestScale(world)
	detail.worldCells = make([]worldCell, len(detail.grid.cells))
	for index, cell := range detail.grid.cells {
		largest := cell.largest * worldScale
		detail.worldCells[index] = worldCell{bounds: cell.bounds.transformed(world, verticalScale).grown(largest * 0.05), largest: largest}
	}
	detail.worldCellsFor, detail.worldCellsScale = world, verticalScale
	return detail.worldCells
}

// resetLevels empties this frame's lists, keeping the previous choice to compare with. When the
// number of levels changes, the batches keep their handles and are all filled again.
func (selection *instanceSelection) resetLevels(levels int) {
	if len(selection.levels) != levels {
		batches := make([]Batch, levels)
		copy(batches, selection.batches)
		selection.levels = make([]levelCells, levels)
		selection.batches = batches
		selection.stale = true
	}
	for level := range selection.levels {
		selection.levels[level].visible = selection.levels[level].visible[:0]
	}
}

// fill copies the instances of the chosen cells of a level into its batch.
func (selection *instanceSelection) fill(store BatchStore, detail *instancedDetail, level int) {
	cells := &selection.levels[level]
	cells.inBatch = append(cells.inBatch[:0], cells.visible...)
	selection.staging = selection.staging[:0]
	offsets := make(map[int]int, len(cells.visible))
	cells.offsets = offsets
	for _, index := range cells.visible {
		cell := detail.grid.cells[index]
		offsets[index] = len(selection.staging) / FloatsPerInstance
		selection.staging = append(selection.staging, detail.grid.packed[cell.first*FloatsPerInstance:(cell.first+cell.count)*FloatsPerInstance]...)
	}
	mesh := detail.mesh.Level(level)
	batch := &selection.batches[level]
	batch.Handle = store.FillBatch(batch.Handle, mesh, selection.staging)
	batch.Mesh, batch.Count = mesh, len(selection.staging)/FloatsPerInstance
}

// largestScale returns the largest axis scale of a transform.
func largestScale(transform graphics.Matrix) float32 {
	largest := 0.0
	for column := 0; column < 3; column++ {
		axis := graphics.Vector{transform[column*4], transform[column*4+1], transform[column*4+2], 0}
		largest = math.Max(largest, math.Sqrt(float64(axis.Dot(axis))))
	}
	return float32(largest)
}
