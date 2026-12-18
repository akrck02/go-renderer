package gltf

import "github.com/akrck02/go-renderer/scene"

// Extension reads what a program's own package keeps in a file's extras, which the loader does
// not know: the extras of a package built on the core. A program passes its extensions to
// LoadScene or ReadScene, each time, in the order they run. There is no list of them anywhere
// else, so a scene loaded without one is read as if the extension did not exist.
//
// Any function may be nil. An error Material or Scene returns stops the loading, and LoadScene
// returns that error as it is, with its own code.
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

// File is the file an extension reads, as it sees it: the accessors its extras name.
type File struct {
	content *gltfContent
}

// beginExtensions tells each extension a file begins.
func (file *gltfFile) beginExtensions() {
	for _, extension := range file.extensions {
		if extension.Begin != nil {
			extension.Begin()
		}
	}
}

// readMaterialExtensions lets each extension read a material the loader built.
func (file *gltfFile) readMaterialExtensions(material *scene.Material, extras map[string]any) error {
	for _, extension := range file.extensions {
		if extension.Material == nil {
			continue
		}
		if err := extension.Material(material, extras, File{content: &file.content}); err != nil {
			return err
		}
	}
	return nil
}

// readSceneExtensions lets each extension read the scene the loader built.
func (file *gltfFile) readSceneExtensions(world *scene.Scene, extras map[string]any) error {
	for _, extension := range file.extensions {
		if extension.Scene == nil {
			continue
		}
		if err := extension.Scene(world, extras, File{content: &file.content}); err != nil {
			return err
		}
	}
	return nil
}
