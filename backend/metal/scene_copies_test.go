package metal

import (
	"runtime"
	"slices"
	"testing"
	"unsafe"
	"weak"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/scene"
)

// A copy is outdated until it is made at the version its object is at: for a mesh, a data
// texture and instances alike, whichever reader took the mark first.
func TestACopyIsOutdatedUntilMadeAtItsObjectsVersion(test *testing.T) {
	mesh, data := &scene.Mesh{}, &scene.DataTexture{}
	var never *metalMesh
	if !never.outdated(mesh.TakeChanges()) {
		test.Fatal("a mesh with no buffers yet is not outdated")
	}
	buffers, texture := &metalMesh{version: mesh.TakeChanges()}, &metalDataTexture{version: data.TakeChanges()}
	mesh.Dirty, data.Dirty = true, true
	mesh.TakeChanges() // another renderer, or the planner, takes the marks first
	data.TakeChanges()
	if !buffers.outdated(mesh.TakeChanges()) || !texture.outdated(data.TakeChanges()) {
		test.Error("copies made before an edit are not outdated once another reader took its mark")
	}
	buffers.version, texture.version = mesh.TakeChanges(), data.TakeChanges()
	if buffers.outdated(mesh.TakeChanges()) || texture.outdated(data.TakeChanges()) {
		test.Error("copies made after the edit are outdated")
	}
}

// The ground depth map draws every instance, before the main pass's planner takes the instances'
// marks. A program that adds instances in one frame and again in the next must outdate the copy
// made the first time, or the map keeps the old instances and draws more of them than its buffer holds.
func TestTheGroundDepthCopyFollowsInstancesAddedAgainBeforeThePlannerLooked(test *testing.T) {
	instances := &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}, Dirty: true}
	copied := &metalInstances{version: instances.TakeChanges()} // the first frame's ground depth map
	instances.Transforms = append(instances.Transforms, graphics.Identity())
	instances.Dirty = true // the next frame's edit
	if !copied.outdated(instances.TakeChanges()) {
		test.Error("instances added again: the old copy still passes")
	}
	moved := &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity(), graphics.Identity()}}
	copied = &metalInstances{version: moved.TakeChanges()}
	moved.MarkChanged(1)
	if !copied.outdated(moved.TakeChanges()) {
		test.Error("an instance moved: the old copy still passes")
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

// A closed renderer the program still holds never takes from its queue again, so close lets the
// queue go: the copies of objects collected later must not pile up in it.
func TestAClosedRendererQueuesNothingMore(test *testing.T) {
	collected := newCollectedCopies()
	mesh := &scene.Mesh{}
	keepCopy(collected, mesh, &mesh.GPU, &metalMesh{vertices: unsafe.Pointer(new(byte))})
	queue := weak.Make(collected.released)
	collected.close()
	mesh = nil
	if !collectortest.WaitFor(func() bool { return queue.Value() == nil }, func() {}) {
		test.Fatal("close kept the queue that objects collected later would fill")
	}
	if objects := collected.take(); len(objects) != 0 {
		test.Errorf("a mesh collected after close handed back %v", objects)
	}
	_ = mesh
}

// The scene renderer's Close lets go of its pipelines, depth states and device only on the first
// close, which close reports: a second Close (a deferred one after the program's own) must not
// release them again.
func TestOnlyTheFirstCloseReportsItself(test *testing.T) {
	collected := newCollectedCopies()
	if !collected.close() {
		test.Fatal("the first close did not report itself")
	}
	if collected.close() {
		test.Error("a second close reported itself as the first")
	}
}
