package gltf

import (
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/akrck02/go-renderer/scene"
)

// buildMeshes returns, for every glTF mesh, one scene.Mesh per triangle primitive.
func (file *gltfFile) buildMeshes(materials []*scene.Material) ([][]*scene.Mesh, error) {
	meshes := make([][]*scene.Mesh, len(file.content.document.Meshes))
	for meshNumber, definition := range file.content.document.Meshes {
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
	for meshNumber, definition := range file.content.document.Meshes {
		levels, err := detailLevels(definition, meshes)
		if err != nil {
			return err
		}
		if len(levels) == 0 {
			continue
		}
		count := int64(len(levels)) * int64(len(meshes[meshNumber]))
		if err := file.content.memory.reserve(count, bytesPerDetailLevel, "the detail levels of mesh "+strconv.Itoa(meshNumber)); err != nil {
			return err
		}
		for _, mesh := range meshes[meshNumber] {
			mesh.Details = append(mesh.Details, levels...)
		}
	}
	return nil
}

// detailLevels reads the simpler meshes a mesh's "detail" extras list. A mesh number that names
// no mesh, or is not whole, is refused, as any number is (partNumber); an entry with no number,
// or naming a mesh of no triangles, is left out: such a mesh has nothing to draw in its place.
func detailLevels(definition gltfMeshDefinition, meshes [][]*scene.Mesh) ([]scene.DetailLevel, error) {
	entries, _ := definition.Extras["detail"].([]any)
	var levels []scene.DetailLevel
	for _, entry := range entries {
		level, isObject := entry.(map[string]any)
		simplerNumber, hasMesh := level["mesh"].(float64)
		if !isObject || !hasMesh {
			continue
		}
		meshNumber, err := partNumber("detail mesh", simplerNumber, len(meshes))
		if err != nil {
			return nil, err
		}
		if simpler := meshes[meshNumber]; len(simpler) > 0 {
			levels = append(levels, scene.DetailLevel{Mesh: simpler[0], ScreenSize: ExtraNumber(level, "screenSize", 0)})
		}
	}
	return levels, nil
}

func (file *gltfFile) buildPrimitive(mesh gltfMeshDefinition, primitive gltfPrimitiveDefinition, materials []*scene.Material) (*scene.Mesh, error) {
	positionAccessor, hasPositions := primitive.Attributes["POSITION"]
	if !hasPositions || (primitive.Mode != nil && *primitive.Mode != trianglesMode) {
		return nil, nil
	}
	if err := file.checkAttributes(primitive); err != nil {
		return nil, err
	}
	positions, _, err := file.content.ownedAccessor(positionAccessor)
	if err != nil {
		return nil, err
	}
	file.reportNotFinite(positions)
	result := &scene.Mesh{Name: mesh.Name, Positions: positions, Ground: isGround(mesh.Extras) || isGround(primitive.Extras)}
	if normalAccessor, found := primitive.Attributes["NORMAL"]; found {
		if result.Normals, _, err = file.content.ownedAccessor(normalAccessor); err != nil {
			return nil, err
		}
	}
	if result.UVs, err = file.primitiveUVs(primitive); err != nil {
		return nil, err
	}
	if colorAccessor, found := primitive.Attributes["COLOR_0"]; found {
		if result.Colors, err = file.content.readVertexColors(colorAccessor); err != nil {
			return nil, err
		}
	}
	if primitive.Indices != nil {
		if result.Indices, err = file.content.readIndices(*primitive.Indices, len(positions)/positionValues); err != nil {
			return nil, err
		}
	}
	if result.Material, err = primitiveMaterial(primitive, materials); err != nil {
		return nil, err
	}
	return result, nil
}

// attributeTypes are the accessor types glTF allows for the attributes whose type the loader
// relies on ("Meshes", attribute types): a position and a normal are xyz, a colour rgb or rgba.
var attributeTypes = map[string][]string{"POSITION": {"VEC3"}, "NORMAL": {"VEC3"}, "COLOR_0": {"VEC3", "VEC4"}}

// checkAttributes refuses a primitive whose attributes glTF forbids: one of a type attributeTypes
// does not allow, or one whose count is not its positions', which would build a mesh whose
// vertices do not line up (8 position floats are no whole vertex).
func (file *gltfFile) checkAttributes(primitive gltfPrimitiveDefinition) error {
	accessors := file.content.document.Accessors
	vertexCount := -1
	for name, number := range primitive.Attributes {
		if err := checkNumber("accessor", number, len(accessors)); err != nil {
			return err
		}
		accessor := accessors[number]
		if allowed, checked := attributeTypes[name]; checked && !slices.Contains(allowed, accessor.Type) {
			return wrap(InvalidGLTF, "attribute "+name+" is "+accessor.Type+", not "+strings.Join(allowed, " or "), nil)
		}
		if vertexCount >= 0 && accessor.Count != vertexCount {
			return wrap(InvalidGLTF, "the attributes of a primitive have counts "+strconv.Itoa(vertexCount)+" and "+strconv.Itoa(accessor.Count), nil)
		}
		vertexCount = accessor.Count
	}
	return nil
}

// primitiveMaterial is the material a primitive names; nil, the renderer's default, if it names
// none, and refused if its number names no material of the file.
func primitiveMaterial(primitive gltfPrimitiveDefinition, materials []*scene.Material) (*scene.Material, error) {
	if primitive.Material == nil {
		return nil, nil
	}
	if err := checkNumber("material", *primitive.Material, len(materials)); err != nil {
		return nil, err
	}
	return materials[*primitive.Material], nil
}

func isGround(extras map[string]any) bool { return extras["ground"] == true }

func expandRGBToRGBA(rgb []float32) []float32 {
	vertexCount := len(rgb) / 3
	rgba := make([]float32, vertexCount*4)
	for vertex := range vertexCount {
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

type gltfMeshDefinition struct {
	Name       string                    `json:"name"`
	Primitives []gltfPrimitiveDefinition `json:"primitives"`
	Extras     map[string]any            `json:"extras"`
}

type gltfPrimitiveDefinition struct {
	Attributes map[string]int `json:"attributes"`
	Indices    *int           `json:"indices"`
	Material   *int           `json:"material"`
	Mode       *int           `json:"mode"`
	Extras     map[string]any `json:"extras"`
}
