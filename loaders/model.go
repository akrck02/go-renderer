package loaders

import (
	"strconv"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/immediate"
)

const (
	// positionValues is the number of values of a vertex position: x, y and z.
	positionValues = 3
	// pointValues is the number of values of a point LoadModel makes: x, y, z and w.
	pointValues = 4
)

// LoadModel reads the meshes of a glTF 2.0 file (.glb, or .gltf with its buffers beside it or in
// data URIs) into an immediate.Model, for the immediate-mode Renderer: each triangle primitive's positions and
// indices, in any of glTF's component types. Materials, nodes and extras are left out: LoadScene
// reads those. A file using KHR_mesh_quantization is refused with ExtensionRequired: its
// positions are integers that only its nodes' transforms scale back, so LoadScene reads it.
func LoadModel(path string) (*immediate.Model, error) {
	file, err := readGLTFFile(path)
	if err != nil {
		return nil, err
	}
	if file.content.document.uses(quantizationExtension) {
		return nil, failure.Wrap(ExtensionRequired, quantizationExtension+" needs the nodes, which LoadModel does not read", nil)
	}
	return file.buildModel()
}

// buildModel makes a mesh of every triangle primitive that has positions.
func (file *gltfFile) buildModel() (*immediate.Model, error) {
	model := &immediate.Model{}
	for _, mesh := range file.content.document.Meshes {
		for _, primitive := range mesh.Primitives {
			built, found, err := file.buildModelMesh(primitive)
			if err != nil {
				return nil, err
			}
			if found {
				model.Meshes = append(model.Meshes, built)
			}
		}
	}
	return model, nil
}

// buildModelMesh reads one primitive's positions and indices; false for a primitive with no
// positions or that is not made of triangles.
func (file *gltfFile) buildModelMesh(primitive gltfPrimitiveDefinition) (immediate.Mesh, bool, error) {
	positionAccessor, hasPositions := primitive.Attributes["POSITION"]
	if !hasPositions || (primitive.Mode != nil && *primitive.Mode != trianglesMode) {
		return immediate.Mesh{}, false, nil
	}
	positions, _, err := file.content.readAccessor(positionAccessor)
	if err != nil {
		return immediate.Mesh{}, false, err
	}
	// every primitive gets points of its own, even from a shared accessor: counted, so a small
	// file cannot name one big accessor from many primitives and make many copies of it
	points := int64(len(positions) / positionValues)
	if err := file.content.memory.reserve(points*pointValues, bytesPerFloat, "the points of accessor "+strconv.Itoa(positionAccessor)); err != nil {
		return immediate.Mesh{}, false, err
	}
	mesh := immediate.Mesh{Vertices: pointsFromPositions(positions)}
	if primitive.Indices != nil {
		if mesh.Indices, err = file.content.readIndices(*primitive.Indices, len(positions)/positionValues); err != nil {
			return immediate.Mesh{}, false, err
		}
	}
	return mesh, true, nil
}

// pointsFromPositions turns x, y, z triples into points (w = 1).
func pointsFromPositions(positions []float32) []graphics.Vector {
	points := make([]graphics.Vector, len(positions)/positionValues)
	for index := range points {
		start := index * positionValues
		points[index] = graphics.Vector{positions[start], positions[start+1], positions[start+2], 1}
	}
	return points
}
