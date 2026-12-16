package metal

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// A mesh edited and uploaded again must not hide the edit from a second renderer of the same
// scene: once the first one takes the mark with ClearDirty, as uploadMesh does, the second one's
// buffers no longer match the version, while buffers made at that version do. Asking leaves the
// mark alone.
func TestAMeshChangedIsOutdatedForEveryRendererUntilUploadedAtItsVersion(test *testing.T) {
	mesh := &scene.Mesh{}
	var never *metalMesh
	if !never.outdated(mesh) {
		test.Fatal("a mesh with no buffers yet is not outdated")
	}
	old := &metalMesh{version: mesh.Version()}
	mesh.Dirty = true
	if !old.outdated(mesh) || !mesh.Dirty {
		test.Fatalf("a mesh marked Dirty: outdated %v, Dirty left %v", old.outdated(mesh), mesh.Dirty)
	}
	mesh.ClearDirty() // the first renderer
	if !old.outdated(mesh) {
		test.Error("a second renderer's buffers, made before the edit, are not outdated once the mark is taken")
	}
	if current := (&metalMesh{version: mesh.Version()}); current.outdated(mesh) {
		test.Error("buffers made after the edit are outdated")
	}
}

// The seabed map fills its own copy of every instance, before the main pass over water: reading
// a change must leave the instances' marks to the planner, which plans the main pass from them,
// and the copy must follow moved instances as well as added ones.
func TestTheSeabedCopyOfInstancesLeavesTheirMarksToThePlanner(test *testing.T) {
	instances := &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity(), graphics.Identity()}}
	copied := &metalInstances{version: instances.Version()}
	instances.Dirty = true
	if !copied.outdated(instances) || !instances.Dirty {
		test.Fatalf("instances added: outdated %v, Dirty left %v", copied.outdated(instances), instances.Dirty)
	}
	copied.version = instances.Version()
	instances.TakeChanges() // the planner
	if copied.outdated(instances) {
		test.Error("a copy made before the planner took the same change is outdated")
	}
	instances.MarkChanged(1)
	if !copied.outdated(instances) || len(instances.Changed) != 1 {
		test.Errorf("an instance moved: outdated %v, changes left %v", copied.outdated(instances), instances.Changed)
	}
}

// A water level variation is compared by its version, as a mesh is.
func TestALevelVariationChangedIsOutdatedUntilUploadedAtItsVersion(test *testing.T) {
	variation := &scene.LevelVariation{}
	old := &metalVariation{version: variation.Version()}
	variation.Dirty = true
	if !old.outdated(variation) || !variation.Dirty {
		test.Fatalf("grids changed: Dirty left %v", variation.Dirty)
	}
	variation.ClearDirty() // the first renderer
	if !old.outdated(variation) {
		test.Error("a texture made before the change is not outdated once the mark is taken")
	}
	if current := (&metalVariation{version: variation.Version()}); current.outdated(variation) {
		test.Error("a texture made after the change is outdated")
	}
}
