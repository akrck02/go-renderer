package gltf

import "github.com/akrck02/go-renderer/failure"

// Codes of the errors LoadScene, ReadScene and LoadModel return. Their details say which file, buffer or
// accessor; the error underneath, when there is one, is kept.
//
// Their names still begin with "loaders.", the package's name before v0.5.0: a code is a stable
// name that programs check and people search for, so renaming the package leaves it as it was.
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

// Codes of what a loader reports, once for a file, as a warning on log/slog's default logger (the
// program picks it with slog.SetDefault), and reads on.
var (
	// VertexNotFinite is a vertex whose position is not a number or is infinite.
	VertexNotFinite = failure.Define("loaders.vertex-not-finite", "a vertex's position is not a number or is infinite: it is left out of the scene's bounds")
)
