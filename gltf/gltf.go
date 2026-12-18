// Package gltf reads glTF 2.0 files: LoadScene and ReadScene into a scene.Scene, with the
// extras the renderer understands, and LoadModel into meshes for the immediate-mode Renderer.
//
// Which files a scene may name follows who chose it. A scene opened with LoadScene is a file
// the program chose, so the buffers and pictures it names are read wherever the names lead,
// "../textures/…" included, as exporters write them. A scene read from bytes with ReadScene
// came from somewhere nobody chose on this disk (a network, a program's own data). So it names
// no file at all, only what it carries in its binary chunk or data URIs (NamedFileRefused otherwise).
//
// Where each part of a file is read:
//   - gltf.go: the document's JSON, LoadScene and ReadScene
//   - gltf_buffers.go, gltf_accessors.go, gltf_accessors_sparse.go and gltf_memory.go: the
//     binary data, its typed views (sparse ones apart) and the memory they may take
//   - gltf_nodes.go, gltf_meshes.go, gltf_materials.go and gltf_textures.go: the scene's tree,
//     meshes, materials and how textures lie on them (UVs, samplers, transforms)
//   - gltf_pictures.go: every picture a scene names, a texture's or the sky's. It finds where
//     its bytes are, that it is a PNG or JPEG of the format declared, and what decoding it takes
//   - gltf_environment.go, gltf_sky.go and gltf_overlay.go: the renderer's extras (light, fog,
//     snow and wind, the sky, labels and header),
//     with gltf_extras.go reading their numbers
//   - gltf_extensions.go: the extensions a program passes in, to read extras of its own
//   - model.go: LoadModel, for the immediate-mode contract
//   - files.go and presized.go: reading a whole file safely, and lists made at their length
//   - errors.go and quoted.go: the failure codes, and the one place errors are made, quoting at
//     most largestQuotedBytes of a name
package gltf

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// Subset of the glTF 2.0 document used by LoadScene. Field names follow the specification. Each
// part's definition (gltfNodeDefinition, gltfAccessorDefinition…) is in the file that reads it.
type gltfDocument struct {
	Scene       *int                                   `json:"scene"`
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

// checkNumber refuses a number that names none of the count things of a kind the document holds:
// glTF says every number that names a node, mesh, material, texture, sampler, accessor, buffer
// view, buffer or scene names one that exists, and a file that breaks it is refused, not read
// as if the number were not there.
func checkNumber(kind string, number, count int) error {
	_, err := partNumber(kind, float64(number), count)
	return err
}

// partNumber is checkNumber for a number decoded as a JSON number of any kind, as the extras are:
// one that is not whole, such as 0.5, names no part either, and is refused rather than cut to the
// part below. The range is checked before the number becomes an int, as Go leaves the int of a
// float past an int's range to the processor.
func partNumber(kind string, number float64, count int) (int, error) {
	if number != math.Trunc(number) || number < 0 || number >= float64(count) {
		return 0, wrap(InvalidGLTF, kind+" "+strconv.FormatFloat(number, 'g', -1, 64)+" does not exist", nil)
	}
	return int(number), nil
}

// readExtensions are the extensions the loader reads, which a file may require.
var readExtensions = map[string]bool{"KHR_mesh_quantization": true, "EXT_mesh_gpu_instancing": true,
	"KHR_texture_transform": true, "KHR_materials_unlit": true}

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
	extensions    []Extension // what the program passed to read its own extras
}

// gltfContent is what a glTF file holds, read but not yet built into anything: its document, its
// binary buffers, the files and data URIs they name, and the accessors, buffer views and images
// read out of them, within what reading the file may allocate. gltfFile builds the scene and the
// immediate model from it, with the textures they share.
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
// _COLOR); KHR_mesh_quantization; KHR_texture_transform on the base colour texture;
// KHR_materials_unlit as scene.UnlitKind. A file that requires any other extension is refused with
// ExtensionRequired. The extras the renderer reads (sky, ground, labels…), and what makes a file
// invalid-gltf, are in docs/4-guides/4-gltf-extras.md. Extras the loader does not know are read by
// the extensions passed in, in their order (Extension).
func LoadScene(path string, extensions ...Extension) (*scene.Scene, error) {
	file, err := readGLTFFile(path)
	if err != nil {
		return nil, err
	}
	file.extensions = extensions
	return file.buildScene()
}

// ReadScene reads a scene from a .glb file's content, as LoadScene does from its path: for
// programs with no file system (a web page) or that carry their scene inside them. Its buffers
// and pictures must be in the file, or in data URIs. Extensions read the extras the loader does not
// know, as LoadScene's do.
func ReadScene(reader io.Reader, extensions ...Extension) (*scene.Scene, error) {
	content, err := readAllOf(reader, "the .glb's content")
	if err != nil {
		return nil, err
	}
	if !isGLBContainer(content) {
		return nil, wrap(InvalidGLTF, "not a .glb file", nil)
	}
	file := &gltfFile{content: gltfContent{memory: memoryAllowance{fileBytes: int64(len(content))}}, extensions: extensions}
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
			return wrap(InvalidGLTF, "a .glb chunk is cut short", nil)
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
		return wrap(InvalidGLTF, "its JSON", err)
	}
	for _, extension := range document.ExtensionsRequired {
		if !readExtensions[extension] { // glTF: "the loader must not load the asset"
			return wrap(ExtensionRequired, extension, nil)
		}
	}
	return nil
}

func (file *gltfFile) buildScene() (*scene.Scene, error) {
	file.beginExtensions()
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
	if chosen := file.content.document.Scene; chosen != nil {
		if err := checkNumber("scene", *chosen, len(file.content.document.Scenes)); err != nil {
			return nil, err
		}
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
	if err := file.readSceneExtensions(result, sceneExtras); err != nil {
		return nil, err
	}
	return result, nil
}
