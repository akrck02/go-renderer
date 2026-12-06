package scene

import (
	"strconv"

	"github.com/akrck02/go-renderer/graphics"
)

// The change marks are how a program tells the renderers what it changed, and this file is
// their contract. A program sets a mark after an edit; a renderer takes it once it has the new
// state, and the scene counts it so that every renderer sees it:
//
//   - Mesh.Dirty: the geometry changed. A renderer uploads the mesh again, then calls
//     Mesh.ClearDirty, never Dirty = false; other renderers compare Mesh.Version with the one
//     they kept. A renderer calls ClearDirty before it reads Mesh.GPU, so a mesh copied by value
//     does not draw with the original's handles.
//   - Instances.Dirty (instances added or removed) and Instances.Changed (some moved): a renderer
//     calls Instances.TakeChanges and prepares what Instances.ChangedSince names since the
//     version it kept.
//   - LevelVariation.Dirty: the grids changed. A renderer uploads them again, then calls
//     LevelVariation.ClearDirty, as for a mesh.
//
// One scene may be drawn by several renderers (two windows, a view and a small map), each
// planning its own frames. A mark that the first renderer cleared would be gone before the
// second one looked, so the marks are counted instead: every mesh and every set of instances
// keeps a version, and each renderer keeps the version it last saw and compares. After a frame,
// no mark of what it drew is left; UntakenMarks lists those left, for a renderer's tests.

// ClearDirty takes the mesh's Dirty mark and counts it in Version. A backend calls it, instead
// of setting Dirty to false, once it has uploaded the mesh again: the planners of other renderers
// still see that the mesh changed.
//
// A backend calls it before it reads GPU, too: a mesh copied by value (variant := *mesh, with a
// shape of its own) carries the original's handles, which hold the original's shape, and
// ClearDirty drops them, so the copy is uploaded as a mesh never drawn.
func (mesh *Mesh) ClearDirty() {
	mesh.dropCopiedHandles()
	if !mesh.Dirty {
		return
	}
	mesh.Dirty = false
	mesh.version++
}

// dropCopiedHandles forgets GPU when its handles were made for another mesh, the one this mesh
// was copied from: a mesh knows its own address, and a copy's differs from the one it carries.
func (mesh *Mesh) dropCopiedHandles() {
	if mesh.owner == mesh {
		return
	}
	mesh.GPU = nil
	mesh.owner = mesh
}

// Version counts the Dirty marks cleared with ClearDirty. A mesh changed since a renderer last
// looked at it when it is Dirty, or when its version is not the one the renderer kept.
func (mesh *Mesh) Version() uint64 { return mesh.version }

// ClearDirty takes the variation's Dirty mark and counts it in Version, as Mesh.ClearDirty does:
// a backend that draws in several windows uploads the grids again in each, by the version.
func (variation *LevelVariation) ClearDirty() {
	if !variation.Dirty {
		return
	}
	variation.Dirty = false
	variation.version++
}

// Version counts the Dirty marks cleared with ClearDirty.
func (variation *LevelVariation) Version() uint64 { return variation.version }

// changeRecord is the changes taken from a set of instances: every changed instance and every
// Dirty mark counts one in version, and the last instances changed are kept, so each renderer
// finds the ones it has not applied yet.
type changeRecord struct {
	version uint64
	// oldest is the version the kept indices start after. A renderer that last looked before it
	// prepares every instance again: a Dirty mark came since, or its changes were let go of.
	oldest  uint64
	indices []int // the instances changed after oldest, one for each version up to version
}

// TakeChanges moves the Dirty mark and the Changed list into the instances' record, which every
// renderer reads (ChangedSince), and returns the version they reach. Dirty clears the record:
// every instance is prepared again. The record keeps no more indices than there are instances,
// beyond which preparing them all again costs no more.
func (instances *Instances) TakeChanges() uint64 {
	record := &instances.changes
	if instances.Dirty {
		record.version++
		record.oldest, record.indices = record.version, record.indices[:0]
		instances.Dirty, instances.Changed = false, instances.Changed[:0]
		return record.version
	}
	if len(instances.Changed) == 0 {
		return record.version
	}
	if len(record.indices)+len(instances.Changed) > len(instances.Transforms) {
		record.oldest, record.indices = record.version, record.indices[:0]
	}
	record.indices = append(record.indices, instances.Changed...)
	record.version += uint64(len(instances.Changed))
	instances.Changed = instances.Changed[:0]
	return record.version
}

// Version is the version TakeChanges would return now, without taking the marks: a reader that
// only needs to know whether the instances changed leaves them for the backends that read them.
func (instances *Instances) Version() uint64 {
	if instances.Dirty {
		return instances.changes.version + 1
	}
	return instances.changes.version + uint64(len(instances.Changed))
}

// ChangedSince returns the instances changed after a version that TakeChanges returned, or whole
// true when every instance must be prepared again. The indices are the record's own: they hold
// until the next TakeChanges.
func (instances *Instances) ChangedSince(version uint64) (indices []int, whole bool) {
	record := &instances.changes
	if version < record.oldest || version > record.version {
		return nil, true
	}
	return record.indices[version-record.oldest:], false
}

// UntakenMarks lists the change marks a renderer has left on the scene's visible nodes and its
// water: a mesh still Dirty, instances still Dirty or with Changed, a level variation still
// Dirty. A renderer takes the marks of what it draws, so after it draws a scene every part of
// which is in view the list is empty; its tests check that, so a renderer that forgets a mark
// fails a test, not a frame. A simpler version of a mesh (Mesh.Details) is left out: it is taken
// only when it is drawn.
func (scene *Scene) UntakenMarks() []string {
	var untaken []string
	scene.Walk(func(node *Node, _ graphics.Matrix) {
		if node.Mesh != nil && node.Mesh.Dirty {
			untaken = append(untaken, "mesh of node "+strconv.Quote(node.Name)+" is still Dirty")
		}
		if node.Instances != nil && (node.Instances.Dirty || len(node.Instances.Changed) > 0) {
			untaken = append(untaken, "instances of node "+strconv.Quote(node.Name)+" are still marked")
		}
	})
	if water := scene.Environment.Water; water != nil && water.Variation != nil && water.Variation.Dirty {
		untaken = append(untaken, "the water's level variation is still Dirty")
	}
	return untaken
}
