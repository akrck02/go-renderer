package metal

import (
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/collectortest"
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

// The seabed map draws every instance, and is drawn before the main pass takes the instances'
// marks. A program that adds instances in one frame and again in the next, with no main pass
// taking the first mark in between, leaves Dirty set both times: the copy made the first time must not pass for the second, or the seabed
// keeps the old instances and draws more of them than its buffer holds. sceneplan's own seabed
// check (fittedCaster.holds) redraws whenever Dirty is pending, for that reason.
func TestTheSeabedCopyFollowsInstancesAddedAgainBeforeThePlannerTookTheFirstChange(test *testing.T) {
	instances := &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}, Dirty: true}
	copied := &metalInstances{version: instances.Version()} // the first frame's seabed
	instances.Transforms = append(instances.Transforms, graphics.Identity())
	instances.Dirty = true // the next frame's edit
	if !copied.outdated(instances) {
		test.Error("instances added again before the planner took the first change: the old copy still passes")
	}
	moved := &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity(), graphics.Identity()}}
	moved.MarkChanged(1)
	copied = &metalInstances{version: moved.Version()}
	moved.Transforms = append(moved.Transforms, graphics.Identity())
	moved.Dirty = true
	if !copied.outdated(moved) {
		test.Error("an instance moved, then one added, before the planner took either: the old copy still passes")
	}
}

// takeUntilCollected takes from collected until it hands back objects, or the collector's
// deadline passes.
func takeUntilCollected(collected *collectedCopies) []unsafe.Pointer {
	var objects []unsafe.Pointer
	collectortest.WaitFor(func() bool { return len(objects) > 0 }, func() { objects = collected.take() })
	return objects
}

// A mesh the program lets go of hands the renderer every Metal object its copy holds at that
// time, refilled since it was made, for the next frame to let go of on the main thread; a buffer
// it never made is left out.
func TestAMeshLetGoOfHandsBackWhatItsCopyHoldsThen(test *testing.T) {
	collected := newCollectedCopies()
	first, refilled, indices := new(byte), new(byte), new(byte)
	mesh := &scene.Mesh{}
	buffers := &metalMesh{vertices: unsafe.Pointer(first)}
	keepCopy(collected, mesh, &mesh.GPU, buffers)
	*buffers = metalMesh{vertices: unsafe.Pointer(refilled), indices: unsafe.Pointer(indices)} // uploaded again
	mesh = nil
	objects := takeUntilCollected(collected)
	if !slices.Equal(objects, []unsafe.Pointer{unsafe.Pointer(refilled), unsafe.Pointer(indices)}) {
		test.Fatalf("handed back %v, want the refilled vertices %p and indices %p", objects, refilled, indices)
	}
	if again := collected.take(); len(again) != 0 {
		test.Errorf("handed back %v again", again)
	}
	_ = mesh
}

// A sky image the program replaces and lets go of hands back its texture, as a mesh does.
func TestASkyImageLetGoOfHandsBackItsTexture(test *testing.T) {
	collected := newCollectedCopies()
	handle := new(byte)
	image := &scene.SkyImage{}
	texture := &metalTexture{handle: unsafe.Pointer(handle)}
	keepCopy(collected, image, &image.GPU, texture)
	image = nil
	if objects := takeUntilCollected(collected); !slices.Equal(objects, []unsafe.Pointer{unsafe.Pointer(handle)}) {
		test.Fatalf("handed back %v, want the texture %p", objects, handle)
	}
	_ = image
}

// Every frame takes what was collected: one with nothing collected must allocate nothing.
func TestAFrameWithNothingCollectedAllocatesNothing(test *testing.T) {
	collected := newCollectedCopies()
	kept := &scene.Mesh{}
	keepCopy(collected, kept, &kept.GPU, &metalMesh{})
	if allocations := testing.AllocsPerRun(10, func() { collected.take() }); allocations != 0 {
		test.Errorf("a frame's take allocated %v times", allocations)
	}
	if allocations := testing.AllocsPerRun(10, func() { copyIn[*metalMesh](collected, &kept.GPU) }); allocations != 0 {
		test.Errorf("finding a mesh's copy, done for every draw, allocated %v times", allocations)
	}
	runtime.KeepAlive(kept)
}

// A mesh copied by value from one already drawn (variant := *mesh, then reshaped) carries the
// original's copy in its GPU field. It must be uploaded with a copy of its own: drawing the
// original's would draw the wrong shape, and once the original is collected its buffers are let
// go of while the variant would still draw them (q286).
func TestAVariantCopiedFromADrawnMeshGetsACopyOfItsOwn(test *testing.T) {
	collected := newCollectedCopies()
	originalVertices, variantVertices := new(byte), new(byte)
	original := &scene.Mesh{}
	keepCopy(collected, original, &original.GPU, &metalMesh{vertices: unsafe.Pointer(originalVertices)})
	variant := new(scene.Mesh)
	*variant = *original
	if found := copyIn[*metalMesh](collected, &variant.GPU); found != nil {
		test.Fatalf("the variant found the original's copy %+v", found)
	}
	keepCopy(collected, variant, &variant.GPU, &metalMesh{vertices: unsafe.Pointer(variantVertices)})
	original = nil
	if objects := takeUntilCollected(collected); !slices.Equal(objects, []unsafe.Pointer{unsafe.Pointer(originalVertices)}) {
		test.Fatalf("handed back %v, want only the original's vertices %p", objects, originalVertices)
	}
	if found := copyIn[*metalMesh](collected, &variant.GPU); found == nil || found.vertices != unsafe.Pointer(variantVertices) {
		test.Errorf("the variant's own copy is gone: %+v", found)
	}
	_ = original
}

// Two renderers drawing one mesh each keep and let go of their own copy: the second never draws
// the first one's, so it does not lose it when the first renderer is gone.
func TestEachRendererKeepsAndLetsGoOfItsOwnCopy(test *testing.T) {
	first, second := newCollectedCopies(), newCollectedCopies()
	firstVertices, secondVertices := new(byte), new(byte)
	mesh := &scene.Mesh{}
	keepCopy(first, mesh, &mesh.GPU, &metalMesh{vertices: unsafe.Pointer(firstVertices)})
	if found := copyIn[*metalMesh](second, &mesh.GPU); found != nil {
		test.Fatalf("the second renderer found the first one's copy %+v", found)
	}
	keepCopy(second, mesh, &mesh.GPU, &metalMesh{vertices: unsafe.Pointer(secondVertices)})
	if found := copyIn[*metalMesh](first, &mesh.GPU); found == nil || found.vertices != unsafe.Pointer(firstVertices) {
		test.Fatalf("the first renderer lost its copy: %+v", found)
	}
	first, mesh = nil, nil
	if objects := takeUntilCollected(second); !slices.Equal(objects, []unsafe.Pointer{unsafe.Pointer(secondVertices)}) {
		test.Fatalf("the second renderer was handed %v, want its own vertices %p", objects, secondVertices)
	}
	_, _ = first, mesh
}
