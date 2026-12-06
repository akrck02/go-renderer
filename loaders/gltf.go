// Package loaders reads glTF 2.0 files: LoadScene and ReadScene into a scene.Scene, with the
// extras the renderer understands, and LoadModel into meshes for the immediate-mode Renderer.
package loaders

import (
	"cmp"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Subset of the glTF 2.0 document used by LoadScene. Field names follow the specification.
type gltfDocument struct {
	Scene       int                                    `json:"scene"`
	Scenes      presizedList[gltfSceneDefinition]      `json:"scenes"`
	Nodes       presizedList[gltfNodeDefinition]       `json:"nodes"`
	Meshes      presizedList[gltfMeshDefinition]       `json:"meshes"`
	Materials   presizedList[gltfMaterialDefinition]   `json:"materials"`
	Accessors   presizedList[gltfAccessorDefinition]   `json:"accessors"`
	BufferViews presizedList[gltfBufferViewDefinition] `json:"bufferViews"`
	Buffers     presizedList[gltfBufferDefinition]     `json:"buffers"`
	Textures    presizedList[gltfTextureDefinition]    `json:"textures"`
	Images      presizedList[gltfImageDefinition]      `json:"images"`
	Samplers    presizedList[gltfSamplerDefinition]    `json:"samplers"`
	// ExtensionsRequired are the extensions a loader must read to load the file at all;
	// ExtensionsUsed are all those the file uses.
	ExtensionsRequired []string `json:"extensionsRequired"`
	ExtensionsUsed     []string `json:"extensionsUsed"`
}

// readExtensions are the extensions the loader reads, which a file may require.
var readExtensions = map[string]bool{"KHR_mesh_quantization": true, "EXT_mesh_gpu_instancing": true,
	"KHR_texture_transform": true}

// quantizationExtension stores positions as integers that the nodes' transforms scale back.
const quantizationExtension = "KHR_mesh_quantization"

// uses tells whether a document uses an extension, as used or as required.
func (document *gltfDocument) uses(extension string) bool {
	return slices.Contains(document.ExtensionsUsed, extension) || slices.Contains(document.ExtensionsRequired, extension)
}

type gltfSceneDefinition struct {
	Nodes  []int          `json:"nodes"`
	Extras map[string]any `json:"extras"`
}

type gltfNodeDefinition struct {
	Name        string    `json:"name"`
	Mesh        *int      `json:"mesh"`
	Children    []int     `json:"children"`
	Matrix      []float32 `json:"matrix"`
	Translation []float32 `json:"translation"`
	Rotation    []float32 `json:"rotation"`
	Scale       []float32 `json:"scale"`
	Extensions  struct {
		Instancing *gltfInstancingExtension `json:"EXT_mesh_gpu_instancing"`
	} `json:"extensions"`
	Extras map[string]any `json:"extras"`
}

type gltfInstancingExtension struct {
	Attributes map[string]int `json:"attributes"`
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

type gltfMaterialDefinition struct {
	Name                 string `json:"name"`
	PbrMetallicRoughness struct {
		BaseColorFactor  []float32         `json:"baseColorFactor"`
		BaseColorTexture *gltfTextureUsage `json:"baseColorTexture"`
	} `json:"pbrMetallicRoughness"`
	DoubleSided bool           `json:"doubleSided"`
	AlphaMode   string         `json:"alphaMode"`
	AlphaCutoff *float32       `json:"alphaCutoff"`
	Extras      map[string]any `json:"extras"`
}

type gltfAccessorDefinition struct {
	BufferView    *int                  `json:"bufferView"`
	ByteOffset    int                   `json:"byteOffset"`
	ComponentType int                   `json:"componentType"`
	Normalized    bool                  `json:"normalized"`
	Count         int                   `json:"count"`
	Type          string                `json:"type"`
	Sparse        *gltfSparseDefinition `json:"sparse"`
}

type gltfBufferViewDefinition struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	ByteStride int `json:"byteStride"`
}

type gltfBufferDefinition struct {
	URI string `json:"uri"` // a buffer's byteLength is not needed: its views are checked against its bytes
}

const (
	glbMagic          = 0x46546C67
	glbJSONChunk      = 0x4E4F534A
	glbBinaryChunk    = 0x004E4942
	trianglesMode     = 4
	componentByte     = 5120
	componentUnsigned = 5121
	componentShort    = 5122
	componentUShort   = 5123
	componentUInt     = 5125
	componentFloat    = 5126
)

// maximumZeroElements is how many elements an accessor without a buffer view may hold: it reads
// as zeros the file does not store, so its count alone would decide how much memory is taken.
// 2²⁴ is more than any mesh the loader is for (float32 counts its vertices exactly that far).
const maximumZeroElements = 1 << 24

var componentsPerElement = map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4, "MAT4": 16}

var bytesPerComponent = map[int]int{componentByte: 1, componentUnsigned: 1, componentShort: 2, componentUShort: 2, componentUInt: 4, componentFloat: 4}

// gltfFile is a parsed document with its binary buffers.
type gltfFile struct {
	document  gltfDocument
	buffers   [][]byte
	directory string                 // folder of the file, for external buffers and sky images; "" when it has none (ReadScene)
	textures  map[int]*scene.Texture // made so far, by the document's texture number: materials share them
	pictures  map[int]*draw2d.Image  // decoded so far, by the document's image number: textures share them
	memory    memoryAllowance        // what reading the file may allocate, and has
	decoded   map[int]*decodedAccessor
	// toldNotFinite is true once the file was reported for a vertex that is not finite
	toldNotFinite bool
}

// LoadScene reads a glTF 2.0 file (.glb, or .gltf with its buffers beside it or in data URIs)
// into a scene.Scene.
//
// Supported: triangle primitives with POSITION, NORMAL, COLOR_0, TEXCOORD_0 (or the UV set the base
// colour texture names) and indices; node
// trees with matrix or TRS; sparse accessors; material base colour, its texture (PNG or JPEG, in
// the file or beside it; its sampler's wrapping along u, and nearest magnification as sharp),
// doubleSided, alphaMode and alphaCutoff; EXT_mesh_gpu_instancing (TRANSLATION, ROTATION, SCALE and a custom
// _COLOR); KHR_mesh_quantization; KHR_texture_transform on the base colour texture. A file that requires any other extension is refused with
// ExtensionRequired. The extras the renderer reads (sky, water, ground, labels…), and what makes a file
// invalid-gltf, are in docs/4-guides/4-gltf-extras.md.
func LoadScene(path string) (*scene.Scene, error) {
	file, err := readGLTFFile(path)
	if err != nil {
		return nil, err
	}
	return file.buildScene()
}

// ReadScene reads a scene from a .glb file's content, as LoadScene does from its path: for
// programs with no file system (a web page) or that carry their scene inside them. Its buffers
// and pictures must be in the file, or in data URIs.
func ReadScene(reader io.Reader) (*scene.Scene, error) {
	content, err := readAllOf(reader, "the .glb's content")
	if err != nil {
		return nil, err
	}
	if !isGLBContainer(content) {
		return nil, failure.Wrap(InvalidGLTF, "not a .glb file", nil)
	}
	file := &gltfFile{memory: memoryAllowance{fileBytes: int64(len(content))}}
	if err := file.parseGLBContainer(content); err != nil {
		return nil, err
	}
	if err := file.loadBuffers(); err != nil {
		return nil, err
	}
	return file.buildScene()
}

func readGLTFFile(path string) (*gltfFile, error) {
	content, err := readWholeFile(path, path)
	if err != nil {
		return nil, err
	}
	file := &gltfFile{directory: filepath.Dir(path), memory: memoryAllowance{fileBytes: int64(len(content))}} // "." for a bare file name, never ""
	if isGLBContainer(content) {
		err = file.parseGLBContainer(content)
	} else {
		err = readDocument(content, &file.document)
	}
	if err != nil {
		return nil, err
	}
	return file, file.loadBuffers()
}

func isGLBContainer(content []byte) bool {
	return len(content) >= 12 && binary.LittleEndian.Uint32(content) == glbMagic
}

// parseGLBContainer reads the JSON chunk and the embedded binary chunk of a .glb file.
func (file *gltfFile) parseGLBContainer(content []byte) error {
	var jsonChunk, binaryChunk []byte
	for offset := 12; offset+8 <= len(content); {
		length := binary.LittleEndian.Uint32(content[offset:])
		chunkType := binary.LittleEndian.Uint32(content[offset+4:])
		// compared before it is added to anything: on a 32-bit machine a length past 2 GiB read
		// as an int is negative, and would pass
		if uint64(length) > uint64(len(content)-offset-8) {
			return failure.Wrap(InvalidGLTF, "a .glb chunk is cut short", nil)
		}
		data := content[offset+8 : offset+8+int(length)]
		switch chunkType {
		case glbJSONChunk:
			jsonChunk = data
		case glbBinaryChunk:
			binaryChunk = data
		}
		offset += 8 + int(length)
	}
	file.buffers = [][]byte{binaryChunk}
	return readDocument(jsonChunk, &file.document)
}

// readDocument reads a glTF document's JSON.
func readDocument(content []byte, document *gltfDocument) error {
	if err := json.Unmarshal(content, document); err != nil {
		return failure.Wrap(InvalidGLTF, "its JSON", err)
	}
	for _, extension := range document.ExtensionsRequired {
		if !readExtensions[extension] { // glTF: "the loader must not load the asset"
			return failure.Wrap(ExtensionRequired, extension, nil)
		}
	}
	return nil
}

// loadBuffers reads the buffers a document names by URI: in a data URI, or in a file beside it.
// A buffer without a URI is a .glb's own binary chunk, already read.
func (file *gltfFile) loadBuffers() error {
	for bufferNumber, buffer := range file.document.Buffers {
		if buffer.URI == "" {
			continue
		}
		data, err := file.uriContent(buffer.URI, "buffer "+strconv.Itoa(bufferNumber))
		if err != nil {
			return err
		}
		for len(file.buffers) <= bufferNumber {
			file.buffers = append(file.buffers, nil)
		}
		file.buffers[bufferNumber] = data
		file.memory.fileBytes += int64(len(data))
	}
	return nil
}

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
func (file *gltfFile) findAccessor(accessorNumber int) (accessorBytes, error) {
	name := "accessor " + strconv.Itoa(accessorNumber)
	if accessorNumber < 0 || accessorNumber >= len(file.document.Accessors) {
		return accessorBytes{}, failure.Wrap(InvalidGLTF, name+" does not exist", nil)
	}
	accessor := file.document.Accessors[accessorNumber]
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
	data, err := file.bufferViewBytes(*accessor.BufferView)
	if err != nil {
		return accessorBytes{}, err
	}
	found.data = data
	element := found.valueSize * found.components
	found.stride = cmp.Or(file.document.BufferViews[*accessor.BufferView].ByteStride, element)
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
func (file *gltfFile) decodeAccessor(accessorNumber int) ([]float32, int, error) {
	accessor, err := file.findAccessor(accessorNumber)
	if err != nil {
		return nil, 0, err
	}
	name := "accessor " + strconv.Itoa(accessorNumber)
	if err := file.memory.reserve(int64(accessor.Count)*int64(accessor.components), bytesPerFloat, name); err != nil {
		return nil, 0, err
	}
	values := make([]float32, accessor.Count*accessor.components)
	if accessor.data != nil {
		for element := 0; element < accessor.Count; element++ {
			accessor.readElement(element, values[element*accessor.components:])
		}
	}
	substitutes, err := file.findSparse(accessorNumber, accessor)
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
func (file *gltfFile) readIndices(accessorNumber, vertexCount int) ([]uint32, error) {
	accessor, err := file.findAccessor(accessorNumber)
	if err != nil {
		return nil, err
	}
	if accessor.components != 1 {
		return nil, failure.Wrap(InvalidGLTF, "accessor "+strconv.Itoa(accessorNumber)+" holds indices that are not single numbers", nil)
	}
	if err := file.memory.reserve(int64(accessor.Count), bytesPerIndex, "accessor "+strconv.Itoa(accessorNumber)); err != nil {
		return nil, err
	}
	if vertexCount == 0 && accessor.Count > 0 {
		// no index names a vertex of none, the zeros of an accessor with no buffer view too,
		// which are not read below
		return nil, failure.Wrap(InvalidGLTF, "accessor "+strconv.Itoa(accessorNumber)+" holds indices of a primitive with no vertices", nil)
	}
	indices := make([]uint32, accessor.Count)
	substitutes, err := file.findSparse(accessorNumber, accessor)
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

func (file *gltfFile) buildScene() (*scene.Scene, error) {
	result := scene.New()
	materials, err := file.buildMaterials()
	if err != nil {
		return nil, err
	}
	meshes, err := file.buildMeshes(materials)
	if err != nil {
		return nil, err
	}
	if err := file.attachDetailLevels(meshes); err != nil {
		return nil, err
	}
	rootNodes, sceneExtras, holdsEveryNode := file.rootNodesAndExtras()
	if err := file.memory.reserve(int64(len(file.document.Nodes)), bytesPerNode, "the nodes"); err != nil {
		return nil, err
	}
	built := make([]bool, len(file.document.Nodes))
	for _, nodeNumber := range rootNodes {
		node, err := file.buildTree(nodeNumber, built, meshes)
		if err != nil {
			return nil, err
		}
		result.Nodes = append(result.Nodes, node)
	}
	if holdsEveryNode && slices.Contains(built, false) {
		return nil, failure.Wrap(InvalidGLTF, "nodes that are their own ancestors have no root", nil)
	}
	result.Tags = sceneExtras
	readOverlay(result)
	if environment, found := sceneExtras["environment"].(map[string]any); found {
		applyEnvironment(&result.Environment, environment)
		if err := file.applySky(&result.Environment, environment); err != nil {
			return nil, err
		}
		if err := file.applyLevelVariation(&result.Environment, environment); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// rootNodesAndExtras are the chosen scene's roots and extras. A file without one shows every
// node, from its parentless nodes: holdsEveryNode says so, and that the tree must reach them all.
func (file *gltfFile) rootNodesAndExtras() (roots []int, extras map[string]any, holdsEveryNode bool) {
	document := file.document
	if document.Scene >= 0 && document.Scene < len(document.Scenes) {
		chosen := document.Scenes[document.Scene]
		return chosen.Nodes, chosen.Extras, false
	}
	return parentlessNodes(document.Nodes), nil, true
}

// parentlessNodes are the nodes no other node lists as a child: the roots of a file without scenes.
func parentlessNodes(nodes []gltfNodeDefinition) []int {
	isChild := make([]bool, len(nodes))
	for _, node := range nodes {
		for _, child := range node.Children {
			if child >= 0 && child < len(nodes) {
				isChild[child] = true
			}
		}
	}
	var roots []int
	for nodeNumber, child := range isChild {
		if !child {
			roots = append(roots, nodeNumber)
		}
	}
	return roots
}

// defaultAlphaCutoff is the opacity a material of alphaMode MASK is cut under when it gives none,
// as glTF says.
const defaultAlphaCutoff = 0.5

// alphaCutoffOf is the opacity a material is cut under: its alphaCutoff for alphaMode MASK, or 0,
// which cuts nothing, for the others (glTF ignores alphaCutoff there).
func alphaCutoffOf(definition gltfMaterialDefinition) float32 {
	if definition.AlphaMode != "MASK" {
		return 0
	}
	if definition.AlphaCutoff == nil {
		return defaultAlphaCutoff
	}
	return *definition.AlphaCutoff
}

func (file *gltfFile) buildMaterials() ([]*scene.Material, error) {
	materials := make([]*scene.Material, len(file.document.Materials))
	for materialNumber, definition := range file.document.Materials {
		materials[materialNumber] = &scene.Material{
			Name:        definition.Name,
			Kind:        materialKindFromExtras(definition.Extras),
			BaseColor:   vectorOrDefault(definition.PbrMetallicRoughness.BaseColorFactor, graphics.Vector{1, 1, 1, 1}),
			DoubleSided: definition.DoubleSided,
			Transparent: definition.AlphaMode == "BLEND",
			AlphaCutoff: alphaCutoffOf(definition),
			Sway:        extraNumber(definition.Extras, "sway", 0),
			DepthBias:   extraNumber(definition.Extras, "depthBias", 0),
		}
		materials[materialNumber].Foliage = definition.Extras["foliage"] == true
		if err := file.applyBaseColorTexture(materials[materialNumber], definition.PbrMetallicRoughness.BaseColorTexture); err != nil {
			return nil, err
		}
		if materials[materialNumber].Texture == nil {
			applyBuiltInTexture(materials[materialNumber], definition.Extras)
		}
	}
	return materials, nil
}

// applyBuiltInTexture gives a material the built-in texture its extras name ("texture": "cobbles"),
// repeated "textureScale" times a unit of UV (1 when unset). An unknown name gives none. The older
// "pattern" and "patternScale" still work (deprecated): see applyPatternExtras.
func applyBuiltInTexture(material *scene.Material, extras map[string]any) {
	name, named := extras["texture"].(string)
	if !named {
		applyPatternExtras(material, extras)
		return
	}
	material.Texture, _ = scene.BuiltInTexture(name) // an unknown name leaves the material plain
	scale := extraNumber(extras, "textureScale", 0)
	material.TextureScale = [2]float32{scale, scale}
}

// cellsPerRepeat is how many of a pattern's cells (a stone, a course, a shingle row, a board) one
// repeat of its built-in texture holds.
var cellsPerRepeat = map[string]float32{"cobbles": 5, "masonry": 4, "plaster": 4, "shingles": 6, "planks": 4, "grass": 4}

// applyPatternExtras reads the deprecated "pattern" (a built-in texture's name) and "patternScale"
// (the size of one cell in units of the model, as the procedural patterns had it), turned into
// a texture and the repeats per unit of UV that give cells of that size.
func applyPatternExtras(material *scene.Material, extras map[string]any) {
	name, named := extras["pattern"].(string)
	if !named {
		return
	}
	material.Texture, _ = scene.BuiltInTexture(name) // an unknown name leaves the material plain
	cellSize := extraNumber(extras, "patternScale", 0)
	if material.Texture == nil || cellSize <= 0 {
		return
	}
	scale := 1 / (cellSize * cellsPerRepeat[name])
	material.TextureScale = [2]float32{scale, scale}
}

func materialKindFromExtras(extras map[string]any) scene.MaterialKind {
	switch extras["kind"] {
	case "unlit":
		return scene.UnlitKind
	case "water":
		return scene.WaterKind
	case "waterfall":
		return scene.WaterfallKind
	case "glow":
		return scene.GlowKind
	}
	return scene.LitKind
}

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

// buildTree builds the tree of nodes under a root, marking each in built. It keeps its way down
// the tree in a list, not in the call stack, so a tree as deep as largestNodeDepth is built within
// a console's small, fixed stack (the 3DS's 128 KiB), as Walk walks it.
func (file *gltfFile) buildTree(rootNumber int, built []bool, meshes [][]*scene.Mesh) (*scene.Node, error) {
	root, err := file.buildNode(rootNumber, 1, built, meshes)
	if err != nil {
		return nil, err
	}
	levels := []buildLevel{{parent: root, children: file.document.Nodes[rootNumber].Children, depth: 2}}
	for len(levels) > 0 {
		level := &levels[len(levels)-1]
		if len(level.children) == 0 {
			levels = levels[:len(levels)-1]
			continue
		}
		number, depth := level.children[0], level.depth
		level.children = level.children[1:]
		child, err := file.buildNode(number, depth, built, meshes)
		if err != nil {
			return nil, err
		}
		level.parent.Children = append(level.parent.Children, child)
		levels = append(levels, buildLevel{parent: child, children: file.document.Nodes[number].Children, depth: depth + 1})
	}
	return root, nil
}

// buildNode builds a node, depth levels down its tree, without its children, marking it in built.
// glTF's nodes form trees, so a node met a second time has two parents, or is its own ancestor:
// both are invalid, and building either would copy it once per listing, or forever.
func (file *gltfFile) buildNode(nodeNumber, depth int, built []bool, meshes [][]*scene.Mesh) (*scene.Node, error) {
	if nodeNumber < 0 || nodeNumber >= len(file.document.Nodes) {
		return nil, failure.Wrap(InvalidGLTF, "node "+strconv.Itoa(nodeNumber)+" does not exist", nil)
	}
	if depth > largestNodeDepth {
		return nil, failure.Wrap(NodesTooDeep, "node "+strconv.Itoa(nodeNumber)+" is more than "+strconv.Itoa(largestNodeDepth)+" levels down", nil)
	}
	if built[nodeNumber] {
		return nil, failure.Wrap(InvalidGLTF, "node "+strconv.Itoa(nodeNumber)+" is listed twice in the tree", nil)
	}
	built[nodeNumber] = true
	definition := file.document.Nodes[nodeNumber]
	node := &scene.Node{Name: definition.Name, Transform: nodeTransform(definition), Tags: definition.Extras}
	instances, err := file.readInstances(definition.Extensions.Instancing)
	if err != nil {
		return nil, err
	}
	if definition.Mesh != nil && *definition.Mesh >= 0 && *definition.Mesh < len(meshes) {
		attachPrimitives(node, meshes[*definition.Mesh], instances, isGround(definition.Extras))
	}
	return node, nil
}

func nodeTransform(definition gltfNodeDefinition) graphics.Matrix {
	if len(definition.Matrix) == 16 {
		var matrix graphics.Matrix
		copy(matrix[:], definition.Matrix)
		return matrix
	}
	return graphics.FromTranslationRotationScale(
		vectorOrDefault(definition.Translation, graphics.Vector{}),
		vectorOrDefault(definition.Rotation, graphics.Vector{0, 0, 0, 1}),
		vectorOrDefault(definition.Scale, graphics.Vector{1, 1, 1, 1}),
	)
}

// attachPrimitives puts the first primitive on the node and the others on child nodes. A node
// marked as ground is walkable itself (scene.Node.Ground), with the children it makes for its
// other primitives: the mark is not written on the meshes, which other nodes may show too.
func attachPrimitives(node *scene.Node, primitives []*scene.Mesh, instances *scene.Instances, ground bool) {
	node.Ground = ground
	for primitiveNumber, mesh := range primitives {
		if primitiveNumber == 0 {
			node.Mesh, node.Instances = mesh, instances
			continue
		}
		node.Children = append(node.Children, &scene.Node{Name: node.Name, Transform: graphics.Identity(), Mesh: mesh, Instances: instances, Ground: ground})
	}
}

// readInstances builds the instance transforms and colors of EXT_mesh_gpu_instancing.
func (file *gltfFile) readInstances(extension *gltfInstancingExtension) (*scene.Instances, error) {
	if extension == nil {
		return nil, nil
	}
	attribute := func(name string) ([]float32, int, error) {
		accessorNumber, found := extension.Attributes[name]
		if !found {
			return nil, 0, nil
		}
		return file.readAccessor(accessorNumber)
	}
	translations, _, err := attribute("TRANSLATION")
	if err != nil {
		return nil, err
	}
	rotations, _, err := attribute("ROTATION")
	if err != nil {
		return nil, err
	}
	scales, _, err := attribute("SCALE")
	if err != nil {
		return nil, err
	}
	colors, colorComponents, err := attribute("_COLOR")
	if err != nil {
		return nil, err
	}
	count := max(len(translations)/3, len(rotations)/4, len(scales)/3)
	if err := file.memory.reserve(int64(count), bytesPerInstance, "the instances of a node"); err != nil {
		return nil, err
	}
	return &scene.Instances{
		Transforms: instanceTransforms(count, translations, rotations, scales),
		Colors:     instanceColors(count, colors, colorComponents),
	}, nil
}

func instanceTransforms(count int, translations, rotations, scales []float32) []graphics.Matrix {
	transforms := make([]graphics.Matrix, count)
	for instance := 0; instance < count; instance++ {
		transforms[instance] = graphics.FromTranslationRotationScale(
			elementOrDefault(translations, instance, 3, graphics.Vector{}),
			elementOrDefault(rotations, instance, 4, graphics.Vector{0, 0, 0, 1}),
			elementOrDefault(scales, instance, 3, graphics.Vector{1, 1, 1, 1}),
		)
	}
	return transforms
}

func instanceColors(count int, colors []float32, components int) []graphics.Vector {
	if components < 3 || len(colors) < count*components {
		return nil
	}
	result := make([]graphics.Vector, count)
	for instance := 0; instance < count; instance++ {
		result[instance] = elementOrDefault(colors, instance, components, graphics.Vector{1, 1, 1, 1})
	}
	return result
}

// elementOrDefault returns element number `index` of a flat array with `size` components per element.
func elementOrDefault(values []float32, index, size int, fallback graphics.Vector) graphics.Vector {
	if (index+1)*size > len(values) {
		return fallback
	}
	return vectorOrDefault(values[index*size:(index+1)*size], fallback)
}

func vectorOrDefault(values []float32, fallback graphics.Vector) graphics.Vector {
	result := fallback
	for component := 0; component < len(values) && component < 4; component++ {
		result[component] = values[component]
	}
	return result
}

func extraVector(extras map[string]any, key string, fallback graphics.Vector) graphics.Vector {
	values, _ := extras[key].([]any) // none: the loop below leaves the fallback
	result := fallback
	for component := 0; component < len(values) && component < 4; component++ {
		if number, isNumber := values[component].(float64); isNumber {
			result[component] = float32(number)
		}
	}
	return result
}

func extraNumber(extras map[string]any, key string, fallback float32) float32 {
	if number, isNumber := extras[key].(float64); isNumber {
		return float32(number)
	}
	return fallback
}

// applyEnvironment overrides the environment with the values present in the scene extras.
func applyEnvironment(environment *scene.Environment, extras map[string]any) {
	environment.SunDirection = extraVector(extras, "sunDirection", environment.SunDirection).Normalize()
	environment.SunColor = extraVector(extras, "sunColor", environment.SunColor)
	environment.SkyZenith = extraVector(extras, "skyZenith", environment.SkyZenith)
	environment.SkyHorizon = extraVector(extras, "skyHorizon", environment.SkyHorizon)
	environment.GroundAmbient = extraVector(extras, "groundAmbient", environment.GroundAmbient)
	environment.Ambient = extraNumber(extras, "ambient", environment.Ambient)
	environment.VerticalScale = extraNumber(extras, "verticalScale", environment.VerticalScale)
	environment.FogColor = environment.SkyHorizon
	if fog, found := extras["fog"].(map[string]any); found {
		applyFog(environment, fog)
	}
	if water, found := extras["water"].(map[string]any); found {
		environment.Water = waterFromExtras(water)
	}
	if snow, found := extras["snow"].(map[string]any); found {
		environment.Snow = &scene.Snow{Level: extraNumber(snow, "level", 0), Blend: extraNumber(snow, "blend", 0),
			Color: extraVector(snow, "color", graphics.Vector{0.92, 0.94, 0.97, 1})}
	}
	environment.FoliageTint = extraVector(extras, "foliageTint", environment.FoliageTint)
	if wind, found := extras["wind"].(map[string]any); found {
		environment.Wind.Direction = extraVector(wind, "direction", environment.Wind.Direction).Normalize()
		environment.Wind.Strength = extraNumber(wind, "strength", environment.Wind.Strength)
	}
}

func applyFog(environment *scene.Environment, fog map[string]any) {
	environment.FogColor = extraVector(fog, "color", environment.FogColor)
	environment.FogNear = extraNumber(fog, "near", 0)
	environment.FogFar = extraNumber(fog, "far", 0)
}

func waterFromExtras(water map[string]any) *scene.Water {
	return &scene.Water{
		Level:      extraNumber(water, "level", 0),
		Deep:       extraVector(water, "deep", graphics.Vector{0.05, 0.22, 0.28, 0.85}),
		Shallow:    extraVector(water, "shallow", graphics.Vector{0.3, 0.62, 0.6, 0.5}),
		Size:       extraNumber(water, "size", 1000),
		WaveLength: extraNumber(water, "waveLength", 0),
		FloorDepth: extraNumber(water, "floorDepth", 0),
		ColorDepth: extraNumber(water, "colorDepth", 0),
		ShoreFade:  extraNumber(water, "shoreFade", 0),
	}
}
