package loaders

import (
	"strconv"

	"github.com/akrck02/go-renderer/scene"
)

// buildMeshes returns, for every glTF mesh, one scene.Mesh per triangle primitive.
func (file *gltfFile) buildMeshes(materials []*scene.Material) ([][]*scene.Mesh, error) {
	meshes := make([][]*scene.Mesh, len(file.document.Meshes))
	for meshNumber, definition := range file.document.Meshes {
		for _, primitive := range definition.Primitives {
			mesh, err := file.buildPrimitive(definition, primitive, materials)
			if err != nil {
				return nil, err
			}
			if mesh != nil {
				meshes[meshNumber] = append(meshes[meshNumber], mesh)
			}
		}
	}
	return meshes, nil
}

// attachDetailLevels links the simpler versions a mesh names in its extras:
// "detail": [{"mesh": index, "screenSize": fraction of the screen height}, ...], finer first.
// attachDetailLevels gives each primitive of a mesh the simpler meshes its "detail" extras list.
// Every primitive gets the whole list, so a file of many primitives and a long list multiplies
// them: they count against the file's memory (DeclaresTooMuch), as nodes and instances do.
func (file *gltfFile) attachDetailLevels(meshes [][]*scene.Mesh) error {
	for meshNumber, definition := range file.document.Meshes {
		levels := detailLevels(definition, meshes)
		if len(levels) == 0 {
			continue
		}
		count := int64(len(levels)) * int64(len(meshes[meshNumber]))
		if err := file.memory.reserve(count, bytesPerDetailLevel, "the detail levels of mesh "+strconv.Itoa(meshNumber)); err != nil {
			return err
		}
		for _, mesh := range meshes[meshNumber] {
			mesh.Details = append(mesh.Details, levels...)
		}
	}
	return nil
}

// detailLevels reads the simpler meshes a mesh's "detail" extras list, leaving out entries that
// name no built mesh.
func detailLevels(definition gltfMeshDefinition, meshes [][]*scene.Mesh) []scene.DetailLevel {
	entries, _ := definition.Extras["detail"].([]any)
	var levels []scene.DetailLevel
	for _, entry := range entries {
		level, isObject := entry.(map[string]any)
		simplerNumber, hasMesh := level["mesh"].(float64)
		if !isObject || !hasMesh || simplerNumber < 0 || int(simplerNumber) >= len(meshes) || len(meshes[int(simplerNumber)]) == 0 {
			continue
		}
		levels = append(levels, scene.DetailLevel{Mesh: meshes[int(simplerNumber)][0], ScreenSize: extraNumber(level, "screenSize", 0)})
	}
	return levels
}

func (file *gltfFile) buildPrimitive(mesh gltfMeshDefinition, primitive gltfPrimitiveDefinition, materials []*scene.Material) (*scene.Mesh, error) {
	positionAccessor, hasPositions := primitive.Attributes["POSITION"]
	if !hasPositions || (primitive.Mode != nil && *primitive.Mode != trianglesMode) {
		return nil, nil
	}
	positions, _, err := file.ownedAccessor(positionAccessor)
	if err != nil {
		return nil, err
	}
	file.reportNotFinite(positions)
	result := &scene.Mesh{Name: mesh.Name, Positions: positions, Ground: isGround(mesh.Extras) || isGround(primitive.Extras)}
	if normalAccessor, found := primitive.Attributes["NORMAL"]; found {
		if result.Normals, _, err = file.ownedAccessor(normalAccessor); err != nil {
			return nil, err
		}
	}
	if result.UVs, err = file.primitiveUVs(primitive); err != nil {
		return nil, err
	}
	if colorAccessor, found := primitive.Attributes["COLOR_0"]; found {
		if result.Colors, err = file.readVertexColors(colorAccessor); err != nil {
			return nil, err
		}
	}
	if primitive.Indices != nil {
		if result.Indices, err = file.readIndices(*primitive.Indices, len(positions)/positionValues); err != nil {
			return nil, err
		}
	}
	if primitive.Material != nil && *primitive.Material >= 0 && *primitive.Material < len(materials) {
		result.Material = materials[*primitive.Material]
	}
	return result, nil
}

func isGround(extras map[string]any) bool { return extras["ground"] == true }

// readVertexColors reads COLOR_0 as RGBA, adding opaque alpha to RGB colors.
func (file *gltfFile) readVertexColors(accessorNumber int) ([]float32, error) {
	colors, components, err := file.readAccessor(accessorNumber)
	if err != nil {
		return nil, err
	}
	if components == 4 {
		colors, _, err = file.ownedAccessor(accessorNumber)
		return colors, err
	}
	if err := file.memory.reserve(int64(len(colors)/3)*4, bytesPerFloat, "accessor "+strconv.Itoa(accessorNumber)); err != nil {
		return nil, err
	}
	return expandRGBToRGBA(colors), nil
}

func expandRGBToRGBA(rgb []float32) []float32 {
	vertexCount := len(rgb) / 3
	rgba := make([]float32, vertexCount*4)
	for vertex := 0; vertex < vertexCount; vertex++ {
		copy(rgba[4*vertex:4*vertex+3], rgb[3*vertex:3*vertex+3])
		rgba[4*vertex+3] = 1
	}
	return rgba
}

// largestNodeDepth is how deep a file's tree of nodes may be: a skeleton is a few dozen joints
// deep. Building and walking the tree keep a list of its levels, not a call a level, but each
// level still costs that list some bytes, and 200,000 levels from a 4 MB file took 128 MB of
// stack when they did recurse.
const largestNodeDepth = 1024

// buildLevel is one level of a tree being built: the node whose children are being built, the
// numbers of those still to build, and how deep they are.
type buildLevel struct {
	parent   *scene.Node
	children []int
	depth    int
}
