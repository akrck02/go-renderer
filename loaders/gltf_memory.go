package loaders

import (
	"log/slog"
	"math"
	"slices"
	"strconv"
	"unsafe"

	"github.com/akrck02/go-renderer/failure"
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
	// bytesPerNode is a node: its definition as read from the file and the scene's node made of it.
	// A node may be written in three bytes ({},), so nodes alone could take a hundred times their
	// file.
	bytesPerNode = int64(unsafe.Sizeof(gltfNodeDefinition{}) + unsafe.Sizeof(scene.Node{}))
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
	allowance := max(smallestAllowance, memory.fileBytes*allowancePerFileByte)
	if count > (allowance-memory.allocated)/bytesEach {
		return failure.Wrap(DeclaresTooMuch, what, nil)
	}
	memory.allocated += count * bytesEach
	return nil
}

// decodedAccessor is an accessor's values, read once, and whether a mesh keeps them.
type decodedAccessor struct {
	values     []float32
	components int
	handedOut  bool
}

// readAccessor returns an accessor's values as floats and the number of components per element,
// decoded the first time: every later reader gets the same values, which it must not change.
func (content *gltfContent) readAccessor(accessorNumber int) ([]float32, int, error) {
	if decoded, found := content.decoded[accessorNumber]; found {
		return decoded.values, decoded.components, nil
	}
	values, components, err := content.decodeAccessor(accessorNumber)
	if err != nil {
		return nil, 0, err
	}
	if content.decoded == nil {
		content.decoded = map[int]*decodedAccessor{}
	}
	content.decoded[accessorNumber] = &decodedAccessor{values: values, components: components}
	return values, components, nil
}

// ownedAccessor returns an accessor's values for the scene to keep: the decoded ones the first
// time, a copy after, so two meshes made from one accessor can each be changed on their own.
func (content *gltfContent) ownedAccessor(accessorNumber int) ([]float32, int, error) {
	values, components, err := content.readAccessor(accessorNumber)
	if err != nil {
		return nil, 0, err
	}
	decoded := content.decoded[accessorNumber]
	if !decoded.handedOut {
		decoded.handedOut = true
		return values, components, nil
	}
	if err := content.memory.reserve(int64(len(values)), bytesPerFloat, "a copy of accessor "+strconv.Itoa(accessorNumber)); err != nil {
		return nil, 0, err
	}
	return slices.Clone(values), components, nil
}

// reportNotFinite warns, once for the file, of a position that is not a number or is infinite (a
// broken export). The file is still read: the scene's bounds leave such vertices out.
func (file *gltfFile) reportNotFinite(positions []float32) {
	if file.toldNotFinite {
		return
	}
	for _, value := range positions {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			file.toldNotFinite = true
			slog.Warn(VertexNotFinite.Error())
			return
		}
	}
}
