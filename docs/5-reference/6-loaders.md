# loaders

```go
import "github.com/akrck02/go-renderer/loaders"
```

Package loaders reads glTF 2.0 files: LoadScene and ReadScene into a
scene.Scene, with the extras the renderer understands, and LoadModel into meshes
for the immediate-mode Renderer.

Which files a scene may name follows who chose it. A scene opened with LoadScene
is a file the program chose, so the buffers and pictures it names are read
wherever the names lead, "../textures/…" included, as exporters write them.
A scene read from bytes with ReadScene came from somewhere nobody chose on this
disk (a network, a program's own data), so it names no file at all: only what it
carries, in its binary chunk or data URIs (NamedFileRefused otherwise).

Where each part of a file is read:
  - gltf.go: the document's JSON, LoadScene and ReadScene
  - gltf_buffers.go, gltf_accessors.go, gltf_accessors_sparse.go and
    gltf_memory.go: the binary data, its typed views (sparse ones apart) and the
    memory they may take
  - gltf_nodes.go, gltf_meshes.go, gltf_materials.go and gltf_textures.go: the
    scene's tree, meshes, materials and how textures lie on them (UVs, samplers,
    transforms)
  - gltf_pictures.go: every picture a scene names, a texture's or the sky's:
    where its bytes are, that it is a PNG or JPEG of the format declared,
    and what decoding it takes
  - gltf_environment.go, gltf_sky.go, gltf_level_variation.go and
    gltf_overlay.go: the renderer's extras (fog and water, the sky, the water's
    changing level, labels and header), with gltf_extras.go reading their
    numbers
  - model.go: LoadModel, for the immediate-mode contract
  - files.go and presized.go: reading a whole file safely, and lists made at
    their length
  - errors.go and quoted.go: the failure codes, and the one place errors are
    made, quoting at most largestQuotedBytes of a name

### Functions

| Function | |
|---|---|
| `func LoadModel(path string) (*immediate.Model, error)` | LoadModel reads the meshes of a glTF 2.0 file (.glb, or .gltf with its buffers beside it or in data URIs) into an immediate.Model, for the immediate-mode Renderer: each triangle primitive's positions and indices, in any of glTF's component types. |
| `func LoadScene(path string) (*scene.Scene, error)` | LoadScene reads a glTF 2.0 file (.glb, or .gltf with its buffers beside it or in data URIs) into a scene.Scene. |
| `func ReadScene(reader io.Reader) (*scene.Scene, error)` | ReadScene reads a scene from a .glb file's content, as LoadScene does from its path: for programs with no file system (a web page) or that carry their scene inside them. |

### Constants and variables

```go
var (
	// FileNotRead is a scene, buffer or image file that could not be opened or read.
	FileNotRead = failure.Define("loaders.file-not-read", "a file of the scene could not be read")
	// NotAFile is a scene, buffer or image path that names no regular file: a device such as
	// /dev/zero, which never ends, a pipe or a folder.
	NotAFile = failure.Define("loaders.not-a-file", "a path of the scene names a device, a pipe or a folder, not a file")
	// NodesTooDeep is a file whose tree of nodes is more levels deep than the loader builds.
	NodesTooDeep = failure.Define("loaders.nodes-too-deep", "the file's nodes are nested deeper than the loader builds")
	// FileTooLarge is a scene, buffer or image file, or a reader given to ReadScene, larger than
	// the loader reads: 2 GiB less a byte, the longest a 32-bit program holds.
	FileTooLarge = failure.Define("loaders.file-too-large", "a file of the scene is larger than the loader reads")
	// InvalidGLTF is a file that is not glTF 2.0, or breaks its rules (a chunk cut short, an
	// accessor past its buffer view, a node with two parents or in a loop, an index past the
	// vertices, a sky cube without six faces). docs/4-guides/4-gltf-extras.md lists them.
	InvalidGLTF = failure.Define("loaders.invalid-gltf", "the file is not valid glTF")
	// UnsupportedAccessor is an accessor of a type or component type the loader does not read.
	UnsupportedAccessor = failure.Define("loaders.unsupported-accessor", "an accessor's type is not supported")
	// ImageNotDecoded is a sky image or a texture's picture that is not a PNG or JPEG, or is damaged.
	ImageNotDecoded = failure.Define("loaders.image-not-decoded", "an image of the scene could not be decoded")
	// DeclaresTooMuch is a file whose accessors, instances, nodes, detail levels or pictures'
	// pixels would take more memory than its size allows: 64 bytes for each of its bytes, and at
	// least 256 MiB.
	DeclaresTooMuch = failure.Define("loaders.declares-too-much", "the file declares more than the loader makes for its size")
	// NamedFileRefused is a scene read from bytes (ReadScene) that names a buffer, picture or sky
	// image in a file: nobody chose it on this disk, and it has no folder of its own, so no file
	// it names is read, wherever the name leads. LoadScene reads them.
	NamedFileRefused = failure.Define("loaders.named-file-refused", "a scene read from bytes names a file, which only a scene opened from a file may")
	// ExtensionRequired is a file that requires an extension the loader does not read (Draco
	// compression, for one): glTF says such a file must not be loaded. Its detail names it.
	ExtensionRequired = failure.Define("loaders.extension-required", "the file requires an extension the loader does not read")
)
```

Codes of the errors LoadScene, ReadScene and LoadModel return.

```go
var (
	// VertexNotFinite is a vertex whose position is not a number or is infinite.
	VertexNotFinite = failure.Define("loaders.vertex-not-finite", "a vertex's position is not a number or is infinite: it is left out of the scene's bounds")
)
```

Codes of what a loader reports, once for a file, as a warning on log/slog's default logger (the program picks it with slog.SetDefault), and reads on.

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
