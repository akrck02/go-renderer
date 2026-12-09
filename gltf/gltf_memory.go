package gltf

import (
	"unsafe"

	"github.com/akrck02/go-renderer/scene"
)

// A file declares how much the loader makes: an accessor's count, an accessor of zeros that
// stores nothing, the same accessor named by many nodes. A file of a kilobyte could ask for
// gigabytes, so each accessor is read once, and what the loader allocates for a file is counted
// against an allowance that grows with the file's size.
const (
	// smallestAllowance is what reading any file may allocate, in bytes (256 MiB): room for a mesh
	// of millions of vertices, or a forest of a million instances, made from a small file.
	smallestAllowance = 256 << 20
	// allowancePerFileByte is how many bytes reading a file may allocate for each byte of it and
	// its buffers. A value grows at most about tenfold: a normalized byte becomes a 4-byte float,
	// and an instance quantized in 10 bytes a 64-byte matrix and its floats; 64 leaves room.
	allowancePerFileByte = 64
	bytesPerFloat        = 4
	// bytesPerByte counts what is already counted in bytes (draw2d.DecodingBytes).
	bytesPerByte  = 1
	bytesPerIndex = 4
	// bytesPerInstance is an instance's transform (16 floats) and colour (4 floats).
	bytesPerInstance = (16 + 4) * bytesPerFloat
	// bytesPerNode is a node: its definition as read from the file, the scene's node made of it,
	// and its place among its parent's children (in a tree a node is a child once at most). A node
	// may be written in three bytes ({},), so nodes alone could take a hundred times their file.
	bytesPerNode = int64(unsafe.Sizeof(gltfNodeDefinition{}) + unsafe.Sizeof(scene.Node{}) + unsafe.Sizeof(&scene.Node{}))
	// bytesPerPrimitiveNode is a child node made for a primitive past its mesh's first, and its
	// place among its parent's children.
	bytesPerPrimitiveNode = int64(unsafe.Sizeof(scene.Node{}) + unsafe.Sizeof(&scene.Node{}))
	// bytesPerDetailLevel is a simpler mesh a primitive is drawn with from afar.
	bytesPerDetailLevel = int64(unsafe.Sizeof(scene.DetailLevel{}))
)

// memoryAllowance counts what reading one file allocates, against what its size allows.
type memoryAllowance struct {
	fileBytes int64 // the file's size, with the buffers it names
	allocated int64
}

// reserve counts count elements of a size the loader is about to allocate, and refuses them,
// with DeclaresTooMuch, past the file's allowance. Counted in 64 bits, so no count overflows.
func (memory *memoryAllowance) reserve(count, bytesEach int64, what string) error {
	if !memory.claim(count, bytesEach) {
		return wrap(DeclaresTooMuch, what, nil)
	}
	return nil
}

// claim counts count elements of a size the loader is about to allocate, if they fit in the
// file's allowance, and says whether they did. It allocates nothing, for callers on repeated
// paths that write their error only when refused.
func (memory *memoryAllowance) claim(count, bytesEach int64) bool {
	allowance := max(smallestAllowance, memory.fileBytes*allowancePerFileByte)
	if count > (allowance-memory.allocated)/bytesEach {
		return false
	}
	memory.allocated += count * bytesEach
	return true
}

// decodedAccessor is an accessor's values, read once, and whether a mesh keeps them.
type decodedAccessor struct {
	values     []float32
	components int
	handedOut  bool
}
