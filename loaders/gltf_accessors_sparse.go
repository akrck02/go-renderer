package loaders

import "strconv"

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
		return sparseSubstitutes{}, wrap(InvalidGLTF, name+"count is out of range", nil)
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
			return sparseSubstitutes{}, wrap(InvalidGLTF, name+"indices name an element the accessor does not have", nil)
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
		return accessorBytes{}, wrap(InvalidGLTF, name+" do not fit in buffer view "+strconv.Itoa(view), nil)
	}
	return accessorBytes{gltfAccessorDefinition: definition, data: data, start: offset, stride: stride,
		components: components, valueSize: valueSize}, nil
}
