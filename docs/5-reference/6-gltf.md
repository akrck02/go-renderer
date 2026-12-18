# gltf

```go
import "github.com/akrck02/go-renderer/gltf"
```

Package gltf reads glTF 2.0 files: LoadScene and ReadScene into a scene.Scene,
with the extras the renderer understands, and LoadModel into meshes for the
immediate-mode Renderer.

Which files a scene may name follows who chose it. A scene opened with LoadScene
is a file the program chose, so the buffers and pictures it names are read
wherever the names lead, "../textures/…" included, as exporters write them.
A scene read from bytes with ReadScene came from somewhere nobody chose on this
disk (a network, a program's own data). So it names no file at all, only what it
carries in its binary chunk or data URIs (NamedFileRefused otherwise).

Where each part of a file is read:
  - gltf.go: the document's JSON, LoadScene and ReadScene
  - gltf_buffers.go, gltf_accessors.go, gltf_accessors_sparse.go and
    gltf_memory.go: the binary data, its typed views (sparse ones apart) and the
    memory they may take
  - gltf_nodes.go, gltf_meshes.go, gltf_materials.go and gltf_textures.go: the
    scene's tree, meshes, materials and how textures lie on them (UVs, samplers,
    transforms)
  - gltf_pictures.go: every picture a scene names, a texture's or the sky's. It
    finds where its bytes are, that it is a PNG or JPEG of the format declared,
    and what decoding it takes
  - gltf_environment.go, gltf_sky.go and gltf_overlay.go: the renderer's extras
    (light, fog, snow and wind, the sky, labels and header), with gltf_extras.go
    reading their numbers
  - gltf_extensions.go: the extensions a program passes in, to read extras of
    its own
  - model.go: LoadModel, for the immediate-mode contract
  - files.go and presized.go: reading a whole file safely, and lists made at
    their length
  - errors.go and quoted.go: the failure codes, and the one place errors are
    made, quoting at most largestQuotedBytes of a name

### Functions

| Function | |
|---|---|
| `func ExtraNumber(extras map[string]any, key string, fallback float32) float32` | ExtraNumber reads the number under key in extras, or fallback when it is missing, not a number or past float32's range, as ExtraVector reads a vector. |
| `func ExtraVector(extras map[string]any, key string, fallback graphics.Vector) graphics.Vector` | ExtraVector reads up to four numbers under key in a node's, a material's or the scene's extras (JSON numbers, so float64) over fallback: a missing key, or a value that is not a number or is past float32's range (1e39), keeps the fallback's. |
| `func LoadModel(path string) (*immediate.Model, error)` | LoadModel reads the meshes of a glTF 2.0 file (.glb, or .gltf with its buffers beside it or in data URIs) into an immediate.Model, for the immediate-mode Renderer: each triangle primitive's positions and indices, in any of glTF's component types. |
| `func LoadScene(path string, extensions ...Extension) (*scene.Scene, error)` | LoadScene reads a glTF 2.0 file (.glb, or .gltf with its buffers beside it or in data URIs) into a scene.Scene. |
| `func ReadScene(reader io.Reader, extensions ...Extension) (*scene.Scene, error)` | ReadScene reads a scene from a .glb file's content, as LoadScene does from its path: for programs with no file system (a web page) or that carry their scene inside them. |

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

### Extension

Extension reads what a program's own package keeps in a file's extras, which the loader does not know: the extras of a package built on the core. A program passes its extensions to LoadScene or ReadScene, each time, in the order they run. There is no list of them anywhere else, so a scene loaded without one is read as if the extension did not exist. Any function may be nil. An error Material or Scene returns stops the loading, and LoadScene returns that error as it is, with its own code.

```go
type Extension struct {
	Name string // which extension this is, for the people reading a program
	// Begin is called once a file's JSON and buffers are read, before the loader builds any of its
	// scene, so an extension that keeps what a file's parts share starts each file afresh, even
	// after a file that failed half-way. A file that cannot be read calls none of its functions.
	Begin func()
	// Material is called for each material, once the loader has built it from the file (its
	// colour, texture and kind), with the material's extras.
	Material func(material *scene.Material, extras map[string]any, file File) error
	// Scene is called once the scene is built, its environment read, with the scene's extras.
	Scene func(world *scene.Scene, extras map[string]any, file File) error
}
```

### File

File is the file an extension reads, as it sees it: the accessors its extras name.

```go
type File struct {
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func (file File) AccessorNamed(extras map[string]any, key string) (values []float32, components int, err error)` | AccessorNamed reads the accessor whose number the extras give under a key, as the loader reads a mesh's: its values, and how many make one element (1 for SCALAR, 3 for VEC3). |

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
