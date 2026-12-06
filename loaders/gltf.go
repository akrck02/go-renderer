// Package loaders reads glTF 2.0 files: LoadScene and ReadScene into a scene.Scene, with the
// extras the renderer understands, and LoadModel into meshes for the immediate-mode Renderer.
//
// Where each part of a file is read:
//   - gltf.go: the document's JSON, LoadScene and ReadScene
//   - gltf_buffers.go, gltf_accessors.go and gltf_memory.go: the binary data, its typed views
//     and the memory they may take
//   - gltf_nodes.go, gltf_meshes.go, gltf_materials.go and gltf_textures.go: the scene's tree,
//     meshes, materials and pictures
//   - gltf_environment.go, gltf_sky.go, gltf_level_variation.go and gltf_overlay.go: the
//     renderer's extras (fog and water, the sky, the water's changing level, labels and header)
//   - model.go: LoadModel, for the immediate-mode contract
//   - files.go and presized.go: reading a whole file safely, and lists made at their length
//   - errors.go: the failure codes
package loaders

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/failure"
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

// gltfFile is a parsed document with its binary buffers.
type gltfFile struct {
	content  gltfContent
	textures gltfTextures
	// toldNotFinite is true once the file was reported for a vertex that is not finite
	toldNotFinite bool
}

// gltfContent is what a glTF file holds, read but not yet built into anything: its document, its
// binary buffers, the files and data URIs they name, and the accessors, buffer views and images
// read out of them, within what reading the file may allocate. The scene and the immediate model
// are both built from it.
type gltfContent struct {
	directory string // folder of the file, for external buffers and pictures; "" when it has none (ReadScene)
	document  gltfDocument
	buffers   [][]byte
	memory    memoryAllowance // what reading the file may allocate, and has
	decoded   map[int]*decodedAccessor
}

// gltfTextures are the textures a file's materials share, each made once, and the pictures they
// share, each decoded once, by the document's texture and image numbers.
type gltfTextures struct {
	made     map[int]*scene.Texture
	pictures map[int]*draw2d.Image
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
	file := &gltfFile{content: gltfContent{memory: memoryAllowance{fileBytes: int64(len(content))}}}
	if err := file.content.parseGLBContainer(content); err != nil {
		return nil, err
	}
	if err := file.content.loadBuffers(); err != nil {
		return nil, err
	}
	return file.buildScene()
}

func readGLTFFile(path string) (*gltfFile, error) {
	content, err := readWholeFile(path, path)
	if err != nil {
		return nil, err
	}
	file := &gltfFile{content: gltfContent{directory: filepath.Dir(path), memory: memoryAllowance{fileBytes: int64(len(content))}}} // "." for a bare file name, never ""
	if isGLBContainer(content) {
		err = file.content.parseGLBContainer(content)
	} else {
		err = readDocument(content, &file.content.document)
	}
	if err != nil {
		return nil, err
	}
	return file, file.content.loadBuffers()
}

func isGLBContainer(content []byte) bool {
	return len(content) >= 12 && binary.LittleEndian.Uint32(content) == glbMagic
}

// parseGLBContainer reads the JSON chunk and the embedded binary chunk of a .glb file.
func (content *gltfContent) parseGLBContainer(container []byte) error {
	var jsonChunk, binaryChunk []byte
	for offset := 12; offset+8 <= len(container); {
		length := binary.LittleEndian.Uint32(container[offset:])
		chunkType := binary.LittleEndian.Uint32(container[offset+4:])
		// compared before it is added to anything: on a 32-bit machine a length past 2 GiB read
		// as an int is negative, and would pass
		if uint64(length) > uint64(len(container)-offset-8) {
			return failure.Wrap(InvalidGLTF, "a .glb chunk is cut short", nil)
		}
		data := container[offset+8 : offset+8+int(length)]
		switch chunkType {
		case glbJSONChunk:
			jsonChunk = data
		case glbBinaryChunk:
			binaryChunk = data
		}
		offset += 8 + int(length)
	}
	content.buffers = [][]byte{binaryChunk}
	return readDocument(jsonChunk, &content.document)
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
func (content *gltfContent) loadBuffers() error {
	for bufferNumber, buffer := range content.document.Buffers {
		if buffer.URI == "" {
			continue
		}
		data, err := content.uriContent(buffer.URI, "buffer "+strconv.Itoa(bufferNumber))
		if err != nil {
			return err
		}
		for len(content.buffers) <= bufferNumber {
			content.buffers = append(content.buffers, nil)
		}
		content.buffers[bufferNumber] = data
		content.memory.fileBytes += int64(len(data))
	}
	return nil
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
	if result.Nodes, err = file.buildTrees(rootNodes, holdsEveryNode, meshes); err != nil {
		return nil, err
	}
	result.Tags = sceneExtras
	readOverlay(result)
	if err := file.applyEnvironmentExtras(&result.Environment, sceneExtras); err != nil {
		return nil, err
	}
	return result, nil
}

// buildTrees builds the tree under each root node. holdsEveryNode tells that the roots were
// found as the nodes no other names, so a node left unbuilt is one of a loop of ancestors.
func (file *gltfFile) buildTrees(rootNodes []int, holdsEveryNode bool, meshes [][]*scene.Mesh) ([]*scene.Node, error) {
	if err := file.content.memory.reserve(int64(len(file.content.document.Nodes)), bytesPerNode, "the nodes"); err != nil {
		return nil, err
	}
	built := make([]bool, len(file.content.document.Nodes))
	var trees []*scene.Node
	for _, nodeNumber := range rootNodes {
		node, err := file.buildTree(nodeNumber, built, meshes)
		if err != nil {
			return nil, err
		}
		trees = append(trees, node)
	}
	if holdsEveryNode && slices.Contains(built, false) {
		return nil, failure.Wrap(InvalidGLTF, "nodes that are their own ancestors have no root", nil)
	}
	return trees, nil
}

// applyEnvironmentExtras applies the scene's "environment" extras, if it has any: light, fog and
// water, the sky, and the level variation.
func (file *gltfFile) applyEnvironmentExtras(environment *scene.Environment, sceneExtras map[string]any) error {
	extras, found := sceneExtras["environment"].(map[string]any)
	if !found {
		return nil
	}
	applyEnvironment(environment, extras)
	if err := file.applySky(environment, extras); err != nil {
		return err
	}
	return file.applyLevelVariation(environment, extras)
}

// rootNodesAndExtras are the chosen scene's roots and extras. A file without one shows every
// node, from its parentless nodes: holdsEveryNode says so, and that the tree must reach them all.
func (file *gltfFile) rootNodesAndExtras() (roots []int, extras map[string]any, holdsEveryNode bool) {
	document := file.content.document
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
