package scene

import (
	"strconv"

	"github.com/akrck02/go-renderer/graphics"
)

// The change marks are how a program tells the renderers what it changed, and this file is
// their contract. A program sets a mark after an edit: Mesh.Dirty (the geometry changed),
// DataTexture.Dirty (a shading's numbers changed), Instances.Dirty (instances added or removed)
// or Instances.MarkChanged (some moved).
//
// Every reader of a mark, whether a backend that uploads or a planner that only looks, calls
// TakeChanges and compares the version it returns with the one it kept: a different version is
// a change. One scene may be drawn by several renderers (two windows, a view and a small map), so
// a mark is never cleared away: TakeChanges counts it into the version, and every reader sees
// it, whichever takes it first. Instances also tell which ones moved (ChangedSince). After a
// frame, no mark of what a renderer drew is left; UntakenMarks lists those left, for its tests.

// TakeChanges counts the mesh's Dirty mark into its version and returns the version: the mesh
// changed since a reader last looked when it is not the version that reader kept.
func (mesh *Mesh) TakeChanges() uint64 {
	if mesh.Dirty {
		mesh.Dirty = false
		mesh.version++
	}
	return mesh.version
}

// TakeChanges counts the data texture's Dirty mark into its version and returns the version, as
// Mesh.TakeChanges does.
func (texture *DataTexture) TakeChanges() uint64 {
	if texture.Dirty {
		texture.Dirty = false
		texture.version++
	}
	return texture.version
}

// changeRecord is the changes taken from a set of instances: every changed instance and every
// Dirty mark counts one in version, and the last instances changed are kept, so each renderer
// finds the ones it has not applied yet.
type changeRecord struct {
	version uint64
	// oldest is the version the kept indices start after. A renderer that last looked before it
	// prepares every instance again: a Dirty mark came since, or its changes were let go of.
	oldest  uint64
	indices []int // the instances changed after oldest, one for each version up to version
	count   int   // how many instances there were at the last take
	counted bool  // count was set: the first take counts the instances, which is no change
}

// TakeChanges moves the Dirty mark and the instances marked changed into the instances' record, which every
// renderer reads (ChangedSince), and returns the version they reach. Dirty clears the record:
// every instance is prepared again, as it is when more instances are marked than there are (one
// marked many times), and when their number changed, Dirty set or not. The same number with other
// instances (one removed, another added) is not seen: that needs Dirty. The record keeps no more indices than there are instances, beyond which
// preparing them all again costs no more.
func (instances *Instances) TakeChanges() uint64 {
	record := &instances.changes
	// instances added or removed without Dirty are taken as Dirty: the indices of the old count
	// cannot name the new instances
	recounted := record.counted && len(instances.Transforms) != record.count
	record.count, record.counted = len(instances.Transforms), true
	if instances.Dirty || len(instances.changed) > len(instances.Transforms) || recounted {
		record.version++
		record.oldest, record.indices = record.version, record.indices[:0]
		instances.Dirty, instances.changed = false, instances.changed[:0]
		return record.version
	}
	if len(instances.changed) == 0 {
		return record.version
	}
	if len(record.indices)+len(instances.changed) > len(instances.Transforms) {
		record.oldest, record.indices = record.version, record.indices[:0]
	}
	if record.indices == nil { // room for one index per instance at once, not a doubling every few frames
		record.indices = make([]int, 0, len(instances.Transforms))
	}
	record.indices = append(record.indices, instances.changed...)
	record.version += uint64(len(instances.changed))
	instances.changed = instances.changed[:0]
	return record.version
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

// UntakenMarks lists the change marks a renderer has left on the scene's visible nodes: a mesh
// still Dirty, instances still Dirty or marked changed, a data texture of a mesh's shading still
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
		if node.Instances != nil && (node.Instances.Dirty || len(node.Instances.changed) > 0) {
			untaken = append(untaken, "instances of node "+strconv.Quote(node.Name)+" are still marked")
		}
		untaken = appendUntakenData(untaken, node)
	})
	return untaken
}

// appendUntakenData adds to untaken each data texture still Dirty of the shading of a node's mesh.
func appendUntakenData(untaken []string, node *Node) []string {
	if node.Mesh == nil || node.Mesh.Material == nil || node.Mesh.Material.Shading == nil {
		return untaken
	}
	for index, texture := range node.Mesh.Material.Shading.DataTextures {
		if texture != nil && texture.Dirty {
			untaken = append(untaken, "data texture "+strconv.Itoa(index)+" of node "+strconv.Quote(node.Name)+"'s shading is still Dirty")
		}
	}
	return untaken
}
