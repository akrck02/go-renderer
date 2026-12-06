package loaders

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/akrck02/go-renderer/failure"
)

// maximumZeroElements is how many elements an accessor without a buffer view may hold: it reads
// as zeros the file does not store, so its count alone would decide how much memory is taken.
// 2²⁴ is more than any mesh the loader is for (float32 counts its vertices exactly that far).
const maximumZeroElements = 1 << 24

var componentsPerElement = map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4, "MAT4": 16}

var bytesPerComponent = map[int]int{componentByte: 1, componentUnsigned: 1, componentShort: 2, componentUShort: 2, componentUInt: 4, componentFloat: 4}

// accessorBytes is where an accessor's values lie: the bytes of its buffer view (none when it has
// no view, so its values are all zero), the first value's offset in them and the step between
// elements.
type accessorBytes struct {
	gltfAccessorDefinition
	data                                 []byte
	start, stride, components, valueSize int
}

// at is the bytes of one component of one element. Its receiver is a pointer, as readElement's
// is: they run once a value, and an accessorBytes, its definition within, is too big to copy so.
func (values *accessorBytes) at(element, component int) []byte {
	return values.data[values.start+element*values.stride+component*values.valueSize:]
}

// findAccessor checks that an accessor exists, is of a type the loader reads and lies inside its
// buffer view, so its values can then be read without checking each one.
func (content *gltfContent) findAccessor(accessorNumber int) (accessorBytes, error) {
	name := "accessor " + strconv.Itoa(accessorNumber)
	if accessorNumber < 0 || accessorNumber >= len(content.document.Accessors) {
		return accessorBytes{}, failure.Wrap(InvalidGLTF, name+" does not exist", nil)
	}
	accessor := content.document.Accessors[accessorNumber]
	found := accessorBytes{gltfAccessorDefinition: accessor, start: accessor.ByteOffset,
		components: componentsPerElement[accessor.Type], valueSize: bytesPerComponent[accessor.ComponentType]}
	if found.components == 0 || found.valueSize == 0 {
		return accessorBytes{}, failure.Wrap(UnsupportedAccessor, fmt.Sprintf("%s: %s of component type %d", name, accessor.Type, accessor.ComponentType), nil)
	}
	if accessor.Count < 0 {
		return accessorBytes{}, failure.Wrap(InvalidGLTF, name+" has a negative count", nil)
	}
	if accessor.BufferView == nil {
		if accessor.Count > maximumZeroElements {
			return accessorBytes{}, failure.Wrap(InvalidGLTF, name+" asks for more zeros than the loader makes", nil)
		}
		return found, nil
	}
	data, err := content.bufferViewBytes(*accessor.BufferView)
	if err != nil {
		return accessorBytes{}, err
	}
	found.data = data
	element := found.valueSize * found.components
	found.stride = cmp.Or(content.document.BufferViews[*accessor.BufferView].ByteStride, element)
	if found.stride < element { // glTF's ACCESSOR_SMALL_BYTESTRIDE: elements would overlap
		return accessorBytes{}, failure.Wrap(InvalidGLTF, fmt.Sprintf("%s: a stride of %d is shorter than its elements of %d bytes", name, found.stride, element), nil)
	}
	if accessor.Count > 0 && !fitsAfter(len(data), found.start, element, found.stride, accessor.Count) {
		return accessorBytes{}, failure.Wrap(InvalidGLTF, name+" runs past its buffer view", nil)
	}
	return found, nil
}

// fitsAfter tells whether count elements of a size, a stride apart, fit in length bytes from an
// offset. It compares before it subtracts and divides rather than multiplies, so no step can
// overflow an int of 32 bits (the 3DS's), whatever numbers a file gives.
func fitsAfter(length, offset, size, stride, count int) bool {
	if offset < 0 || offset > length || length-offset < size {
		return false
	}
	room := length - offset - size // after the first element
	return count-1 <= room/stride
}

// decodeAccessor returns an accessor's values as floats and the number of components per element.
func (content *gltfContent) decodeAccessor(accessorNumber int) ([]float32, int, error) {
	accessor, err := content.findAccessor(accessorNumber)
	if err != nil {
		return nil, 0, err
	}
	name := "accessor " + strconv.Itoa(accessorNumber)
	if err := content.memory.reserve(int64(accessor.Count)*int64(accessor.components), bytesPerFloat, name); err != nil {
		return nil, 0, err
	}
	values := make([]float32, accessor.Count*accessor.components)
	if accessor.data != nil {
		for element := 0; element < accessor.Count; element++ {
			accessor.readElement(element, values[element*accessor.components:])
		}
	}
	substitutes, err := content.findSparse(accessorNumber, accessor)
	if err != nil {
		return nil, 0, err
	}
	for substitute := range substitutes.count {
		element := substitutes.element(substitute)
		substitutes.values.readElement(substitute, values[element*accessor.components:])
	}
	return values, accessor.components, nil
}

// readElement reads one element's components as floats into values. Floats, which most files
// hold, are read straight; the others through readComponent's choice of type.
func (values *accessorBytes) readElement(element int, into []float32) {
	if values.ComponentType == componentFloat {
		data := values.at(element, 0)
		for component := range values.components {
			into[component] = math.Float32frombits(binary.LittleEndian.Uint32(data[component*bytesPerFloat:]))
		}
		return
	}
	for component := range values.components {
		into[component] = readComponent(values.at(element, component), values.ComponentType, values.Normalized)
	}
}

// readComponent decodes one component, mapping normalized integers to [0, 1] or [-1, 1].
func readComponent(data []byte, componentType int, normalized bool) float32 {
	switch componentType {
	case componentFloat:
		return math.Float32frombits(binary.LittleEndian.Uint32(data))
	case componentUnsigned:
		return normalizeUnsigned(float32(data[0]), 255, normalized)
	case componentUShort:
		return normalizeUnsigned(float32(binary.LittleEndian.Uint16(data)), 65535, normalized)
	case componentByte:
		return normalizeSigned(float32(int8(data[0])), 127, normalized)
	case componentShort:
		return normalizeSigned(float32(int16(binary.LittleEndian.Uint16(data))), 32767, normalized)
	case componentUInt:
		return float32(binary.LittleEndian.Uint32(data))
	}
	return 0
}

func normalizeUnsigned(value, maximum float32, normalized bool) float32 {
	if normalized {
		return value / maximum
	}
	return value
}

func normalizeSigned(value, maximum float32, normalized bool) float32 {
	if normalized {
		return float32(math.Max(float64(value/maximum), -1))
	}
	return value
}

// readIndices reads a primitive's indices, each of which must name one of its vertices. They are
// read as whole numbers, not through readAccessor's floats, which lose them past 2²⁴.
func (content *gltfContent) readIndices(accessorNumber, vertexCount int) ([]uint32, error) {
	accessor, err := content.findAccessor(accessorNumber)
	if err != nil {
		return nil, err
	}
	if err := content.checkIndices(accessorNumber, accessor, vertexCount); err != nil {
		return nil, err
	}
	indices := make([]uint32, accessor.Count)
	substitutes, err := content.findSparse(accessorNumber, accessor)
	if err != nil {
		return nil, err
	}
	place := func(position int, values *accessorBytes, element int) error {
		index, isIndex := readIndex(values.at(element, 0), values.ComponentType)
		if !isIndex || index >= uint32(vertexCount) {
			return failure.Wrap(InvalidGLTF, "accessor "+strconv.Itoa(accessorNumber)+" holds an index that names no vertex", nil)
		}
		indices[position] = index
		return nil
	}
	for position := range indices {
		if accessor.data == nil {
			break
		}
		if err := place(position, &accessor, position); err != nil {
			return nil, err
		}
	}
	for substitute := range substitutes.count {
		if err := place(substitutes.element(substitute), &substitutes.values, substitute); err != nil {
			return nil, err
		}
	}
	return indices, nil
}

// checkIndices refuses an accessor that cannot hold a primitive's indices, before they are read,
// and counts them against the file's allowance.
func (content *gltfContent) checkIndices(accessorNumber int, accessor accessorBytes, vertexCount int) error {
	if accessor.components != 1 {
		return failure.Wrap(InvalidGLTF, "accessor "+strconv.Itoa(accessorNumber)+" holds indices that are not single numbers", nil)
	}
	if err := content.memory.reserve(int64(accessor.Count), bytesPerIndex, "accessor "+strconv.Itoa(accessorNumber)); err != nil {
		return err
	}
	if vertexCount == 0 && accessor.Count > 0 {
		// no index names a vertex of none, the zeros of an accessor with no buffer view too,
		// which are not read below
		return failure.Wrap(InvalidGLTF, "accessor "+strconv.Itoa(accessorNumber)+" holds indices of a primitive with no vertices", nil)
	}
	return nil
}

// readIndex decodes one index; glTF stores them only as unsigned bytes, shorts or integers.
func readIndex(data []byte, componentType int) (uint32, bool) {
	switch componentType {
	case componentUnsigned:
		return uint32(data[0]), true
	case componentUShort:
		return uint32(binary.LittleEndian.Uint16(data)), true
	case componentUInt:
		return binary.LittleEndian.Uint32(data), true
	}
	return 0, false
}

// readVertexColors reads COLOR_0 as RGBA, adding opaque alpha to RGB colors.
func (content *gltfContent) readVertexColors(accessorNumber int) ([]float32, error) {
	colors, components, err := content.readAccessor(accessorNumber)
	if err != nil {
		return nil, err
	}
	if components == 4 {
		colors, _, err = content.ownedAccessor(accessorNumber)
		return colors, err
	}
	if err := content.memory.reserve(int64(len(colors)/3)*4, bytesPerFloat, "accessor "+strconv.Itoa(accessorNumber)); err != nil {
		return nil, err
	}
	return expandRGBToRGBA(colors), nil
}

// bufferViewBytes are the bytes of a buffer view.
func (content *gltfContent) bufferViewBytes(number int) ([]byte, error) {
	if number < 0 || number >= len(content.document.BufferViews) {
		return nil, failure.Wrap(InvalidGLTF, "buffer view "+strconv.Itoa(number)+" does not exist", nil)
	}
	view := content.document.BufferViews[number]
	if view.Buffer < 0 || view.Buffer >= len(content.buffers) || view.ByteOffset < 0 || view.ByteLength < 0 ||
		view.ByteLength > len(content.buffers[view.Buffer])-view.ByteOffset {
		return nil, failure.Wrap(InvalidGLTF, "buffer view "+strconv.Itoa(number)+" lies past its buffer", nil)
	}
	return content.buffers[view.Buffer][view.ByteOffset : view.ByteOffset+view.ByteLength], nil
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

// gltfSparseDefinition is an accessor's sparse substitutions: count of its elements, each named
// by an index, take values of their own in place of their base ones.
type gltfSparseDefinition struct {
	Count   int `json:"count"`
	Indices struct {
		BufferView    int `json:"bufferView"`
		ByteOffset    int `json:"byteOffset"`
		ComponentType int `json:"componentType"`
	} `json:"indices"`
	Values struct {
		BufferView int `json:"bufferView"`
		ByteOffset int `json:"byteOffset"`
	} `json:"values"`
}

// sparseSubstitutes are an accessor's sparse substitutions found and checked: which elements
// change, and their new values, read as the accessor's own.
type sparseSubstitutes struct {
	count   int
	indices accessorBytes // the element numbers, one unsigned number each
	values  accessorBytes // the new values, packed one element after another
}

// element is the number of the element the substitute replaces.
func (substitutes sparseSubstitutes) element(substitute int) int {
	element, _ := readIndex(substitutes.indices.at(substitute, 0), substitutes.indices.ComponentType) // checked by findSparse
	return int(element)
}

// findSparse checks an accessor's sparse substitutions: their views hold them all, and each names
// an element of the accessor. An accessor with none gives none.
func (content *gltfContent) findSparse(accessorNumber int, accessor accessorBytes) (sparseSubstitutes, error) {
	sparse := accessor.Sparse
	if sparse == nil {
		return sparseSubstitutes{}, nil
	}
	name := "accessor " + strconv.Itoa(accessorNumber) + "'s sparse "
	if sparse.Count < 0 || sparse.Count > accessor.Count {
		return sparseSubstitutes{}, failure.Wrap(InvalidGLTF, name+"count is out of range", nil)
	}
	indices, err := content.packedValues(sparse.Indices.BufferView, sparse.Indices.ByteOffset, sparse.Count,
		gltfAccessorDefinition{ComponentType: sparse.Indices.ComponentType}, 1, name+"indices")
	if err != nil {
		return sparseSubstitutes{}, err
	}
	values, err := content.packedValues(sparse.Values.BufferView, sparse.Values.ByteOffset, sparse.Count,
		accessor.gltfAccessorDefinition, accessor.components, name+"values")
	if err != nil {
		return sparseSubstitutes{}, err
	}
	for substitute := range sparse.Count {
		element, isIndex := readIndex(indices.at(substitute, 0), indices.ComponentType)
		if !isIndex || element >= uint32(accessor.Count) {
			return sparseSubstitutes{}, failure.Wrap(InvalidGLTF, name+"indices name an element the accessor does not have", nil)
		}
	}
	return sparseSubstitutes{count: sparse.Count, indices: indices, values: values}, nil
}

// packedValues finds count elements packed one after another in a buffer view, from an offset.
func (content *gltfContent) packedValues(view, offset, count int, definition gltfAccessorDefinition, components int, name string) (accessorBytes, error) {
	data, err := content.bufferViewBytes(view)
	if err != nil {
		return accessorBytes{}, err
	}
	valueSize := bytesPerComponent[definition.ComponentType]
	stride := valueSize * components
	if valueSize == 0 || offset < 0 || offset > len(data) || count > (len(data)-offset)/max(stride, 1) {
		return accessorBytes{}, failure.Wrap(InvalidGLTF, name+" do not fit in buffer view "+strconv.Itoa(view), nil)
	}
	return accessorBytes{gltfAccessorDefinition: definition, data: data, start: offset, stride: stride,
		components: components, valueSize: valueSize}, nil
}
