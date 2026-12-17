package metal

import (
	"unsafe"
	"weak"

	"github.com/akrck02/go-renderer/internal/handles"
)

// Each scene object Metal uploads keeps the version it was made from, and is made again when the
// object's version moves on: the version TakeChanges returns (scene/changes.go), which the
// planner and other renderers drawing the same scene see move on too.

// metalMesh is a mesh's buffers on the GPU, kept in Mesh.GPU for each renderer (keepCopy).
type metalMesh struct {
	vertices, indices unsafe.Pointer // indices is nil for a mesh without them
	uvs               unsafe.Pointer // nil until the mesh is drawn with a texture
	count             int            // vertices read by a draw call
	version           uint64         // the mesh's version they were filled from
}

// outdated tells whether the buffers, nil when there are none yet, were filled from another
// version of the mesh than the one it is at.
func (buffers *metalMesh) outdated(version uint64) bool {
	return buffers == nil || buffers.version != version
}

// metalInstances is every instance of a node on the GPU, kept in Instances.GPU: the seabed map
// draws them all.
type metalInstances struct {
	buffer  unsafe.Pointer
	version uint64 // the instances' version it was filled from
}

// outdated tells whether the buffer, nil when there is none yet, was filled from another version
// of the instances than the one they are at: some were added, removed or moved since.
func (buffers *metalInstances) outdated(version uint64) bool {
	return buffers == nil || buffers.version != version
}

// metalVariation is a level variation's grids in a texture, kept in LevelVariation.GPU.
type metalVariation struct {
	handle  unsafe.Pointer
	version uint64 // the variation's version it was filled from
}

// outdated tells whether the texture, nil when there is none yet, was filled from another version
// of the variation than the one it is at.
func (texture *metalVariation) outdated(version uint64) bool {
	return texture == nil || texture.version != version
}

// metalTexture is a sky image's texture, kept in SkyImage.GPU.
type metalTexture struct{ handle unsafe.Pointer }

// sceneCopy is what a scene object holds on the GPU, in its GPU field: its Metal objects are let
// go of together, once the program lets go of the object.
type sceneCopy interface {
	// appendObjects appends the copy's Metal objects to into, leaving out those it has not made.
	appendObjects(into []unsafe.Pointer) []unsafe.Pointer
}

func (buffers *metalMesh) appendObjects(into []unsafe.Pointer) []unsafe.Pointer {
	return appendMade(into, buffers.vertices, buffers.indices, buffers.uvs)
}

func (buffers *metalInstances) appendObjects(into []unsafe.Pointer) []unsafe.Pointer {
	return appendMade(into, buffers.buffer)
}

func (texture *metalVariation) appendObjects(into []unsafe.Pointer) []unsafe.Pointer {
	return appendMade(into, texture.handle)
}

func (texture *metalTexture) appendObjects(into []unsafe.Pointer) []unsafe.Pointer {
	return appendMade(into, texture.handle)
}

// appendMade appends the objects that are not nil to into.
func appendMade(into []unsafe.Pointer, objects ...unsafe.Pointer) []unsafe.Pointer {
	for _, object := range objects {
		if object != nil {
			into = append(into, object)
		}
	}
	return into
}

// collectedCopies gathers the copies of scene objects the program let go of. The collector frees
// an object on a goroutine of its own, where no Metal call may be made, so the renderer takes
// their Metal objects at its next frame, on the main thread, and lets go of them there.
type collectedCopies struct {
	self     weak.Pointer[collectedCopies] // the owner of the copies it keeps (handles.List)
	released *handles.Released[sceneCopy]
	taken    []sceneCopy      // reused from frame to frame
	objects  []unsafe.Pointer // reused from frame to frame
}

func newCollectedCopies() *collectedCopies {
	collected := &collectedCopies{released: &handles.Released[sceneCopy]{}}
	collected.self = weak.Make(collected)
	return collected
}

// copyIn is the copy this renderer keeps in slot, a scene object's GPU field, or the zero Copy
// when it keeps none there. Each renderer keeps its own, and an object copied by value (variant :=
// *mesh) carries the original's copies in its slot: those are not its own, and drawing them would
// draw the original's shape, which is let go of with the original (handles.Kept).
func copyIn[Copy sceneCopy](collected *collectedCopies, slot *any) Copy {
	var kept Copy
	if list := handles.Kept[collectedCopies, Copy](slot); list != nil {
		kept, _, _ = list.Of(collected.self)
	}
	return kept
}

// keepCopy keeps this renderer's copy of an object in slot, the object's GPU field, and hands it
// to collected once the program lets go of the object and it is collected, while collected
// lives. The copy is refilled in place, never replaced, so what it holds then is what gets let go
// of.
func keepCopy[Object any, Copy sceneCopy](collected *collectedCopies, object *Object, slot *any, kept Copy) {
	handles.In[collectedCopies, Copy](slot).Set(collected.self, kept, 0) // the copy keeps its version
	handles.ReleaseWhenCollected(object, weak.Make(collected.released), sceneCopy(kept))
}

// take returns the Metal objects of the copies collected since the last take, for the renderer to
// let go of; they hold until the next take. A frame with nothing collected allocates nothing.
func (collected *collectedCopies) take() []unsafe.Pointer {
	collected.taken = collected.released.Take(collected.taken)
	collected.objects = collected.objects[:0]
	for _, kept := range collected.taken {
		collected.objects = kept.appendObjects(collected.objects)
	}
	clear(collected.taken) // the copies are let go of: the reused list must not keep them
	return collected.objects
}

// metalShading is a shading's pipelines in one renderer, built from its Metal source the first
// time it is drawn and kept in Shading.GPU, or the error that stopped them: a source that does not
// compile is tried once, and its material drawn by the core's shading.
type metalShading struct {
	pipelines scenePipelines
	err       error
}

// scenePipelines are the scene's three pipelines for one library: opaque, blended by alpha, and
// adding light.
type scenePipelines struct{ opaque, blended, additive unsafe.Pointer }

// pipeline is the pipeline for a pass: opaque, or blended by alpha or adding light.
func (pipelines *scenePipelines) pipeline(blended, additive bool) unsafe.Pointer {
	switch {
	case !blended:
		return pipelines.opaque
	case additive:
		return pipelines.additive
	default:
		return pipelines.blended
	}
}

func (shading *metalShading) appendObjects(into []unsafe.Pointer) []unsafe.Pointer {
	return appendMade(into, shading.pipelines.opaque, shading.pipelines.blended, shading.pipelines.additive)
}

// metalDataTexture is a shading's data texture on the GPU, kept in DataTexture.GPU.
type metalDataTexture struct {
	handle  unsafe.Pointer
	version uint64 // the data texture's version it was filled from
}

// outdated tells whether the texture, nil when there is none yet, was filled from another version
// of the data than the one it is at.
func (texture *metalDataTexture) outdated(version uint64) bool {
	return texture == nil || texture.version != version
}

func (texture *metalDataTexture) appendObjects(into []unsafe.Pointer) []unsafe.Pointer {
	return appendMade(into, texture.handle)
}
