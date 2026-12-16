package metal

import (
	"unsafe"

	"github.com/akrck02/go-renderer/scene"
)

// Each scene object Metal uploads keeps the version it was made from, and is made again when the
// object's version moves on (scene/changes.go). The uploader takes a mesh's or a variation's Dirty
// mark with ClearDirty, never by setting it to false, and only reads the instances' marks: their
// planner, and other renderers drawing the same scene, must still see the change.

// metalMesh is a mesh's buffers on the GPU, kept in Mesh.GPU.
type metalMesh struct {
	vertices, indices unsafe.Pointer // indices is nil for a mesh without them
	uvs               unsafe.Pointer // nil until the mesh is drawn with a texture
	count             int            // vertices read by a draw call
	version           uint64         // the mesh's version they were filled from
}

// outdated tells whether the buffers, nil when there are none yet, no longer match the mesh: it
// is marked Dirty, or another renderer took a mark since they were filled.
func (buffers *metalMesh) outdated(mesh *scene.Mesh) bool {
	return buffers == nil || mesh.Dirty || buffers.version != mesh.Version()
}

// metalInstances is every instance of a node on the GPU, kept in Instances.GPU: the seabed map
// draws them all.
type metalInstances struct {
	buffer  unsafe.Pointer
	version uint64 // the instances' version it was filled from
}

// outdated tells whether the buffer, nil when there is none yet, no longer matches the
// instances: some were added, removed or moved. It leaves their marks to the planner. While
// Dirty is pending the version stays where it is through every further edit, so the buffer is
// outdated then too; the planner redraws the seabed map in those frames anyway.
func (buffers *metalInstances) outdated(instances *scene.Instances) bool {
	return buffers == nil || instances.Dirty || buffers.version != instances.Version()
}

// metalVariation is a level variation's grids in a texture, kept in LevelVariation.GPU.
type metalVariation struct {
	handle  unsafe.Pointer
	version uint64 // the variation's version it was filled from
}

// outdated tells whether the texture, nil when there is none yet, no longer matches the
// variation, as metalMesh.outdated does for a mesh.
func (texture *metalVariation) outdated(variation *scene.LevelVariation) bool {
	return texture == nil || variation.Dirty || texture.version != variation.Version()
}
