package gltf

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/scene"
)

// lavaDocument is a triangle whose material's extras say it is lava, and whose scene's extras name
// an accessor of four heights the lava reads.
func lavaDocument() (map[string]any, []byte) {
	document, positions := maskedTriangle()
	heights := littleEndianFloats(1, 2, 3, 4)
	data := slices.Concat(positions, heights)
	document["materials"] = []any{map[string]any{"name": "pool", "extras": map[string]any{"kind": "lava", "glow": 2}}}
	document["accessors"] = []any{
		map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
		map[string]any{"bufferView": 1, "componentType": 5126, "count": 4, "type": "SCALAR"},
	}
	document["bufferViews"] = []any{
		map[string]any{"buffer": 0, "byteLength": len(positions)},
		map[string]any{"buffer": 0, "byteOffset": len(positions), "byteLength": len(heights)},
	}
	document["buffers"] = []any{map[string]any{"byteLength": len(data)}}
	document["scenes"] = []any{map[string]any{"nodes": []int{0}, "extras": map[string]any{"lava": map[string]any{"heights": 1}}}}
	return document, data
}

// lavaExtension is a made-up program's extension: a material whose extras say "lava" gets a
// shading, and the scene's lava extras give the heights it reads, from the file's accessors.
func lavaExtension() Extension {
	return Extension{
		Name: "lava",
		Material: func(material *scene.Material, extras map[string]any, _ File) error {
			if extras["kind"] == "lava" {
				material.Shading = &scene.Shading{Name: "lava"}
				material.Shading.Parameters[0][0] = ExtraNumber(extras, "glow", 1)
			}
			return nil
		},
		Scene: func(world *scene.Scene, extras map[string]any, file File) error {
			lava, found := extras["lava"].(map[string]any)
			if !found {
				return nil
			}
			heights, components, err := file.AccessorNamed(lava, "heights")
			if err != nil {
				return err
			}
			shading := world.Nodes[0].Mesh.Material.Shading
			shading.DataTextures[0] = &scene.DataTexture{Columns: 2, Rows: 2, Channels: components, Values: heights}
			return nil
		},
	}
}

// A program's own package reads what it keeps in a file (lava here, water for the water
// package) through an extension it passes to the loader: the extension sees each material's
// extras, and the scene's extras with the file's accessors.
func TestAnExtensionReadsAMaterialsExtrasAndTheScenesAccessors(test *testing.T) {
	document, data := lavaDocument()
	loaded, err := LoadScene(writeGLB(test, document, data), lavaExtension())
	if err != nil {
		test.Fatal(err)
	}
	shading := loaded.Nodes[0].Mesh.Material.Shading
	if shading == nil || shading.Name != "lava" || shading.Parameters[0][0] != 2 {
		test.Fatalf("the lava material's shading is %+v, want lava glowing 2", shading)
	}
	if texture := shading.DataTextures[0]; texture == nil || !slices.Equal(texture.Values, []float32{1, 2, 3, 4}) || texture.Channels != 1 {
		test.Errorf("the lava's heights are %+v, want 1, 2, 3, 4 in one channel", texture)
	}
}

// Extensions are passed in, never registered: a scene loaded without the extension, after one
// loaded with it, keeps the material plain, and ReadScene takes extensions as LoadScene does.
func TestAnExtensionReadsOnlyTheScenesItIsPassedTo(test *testing.T) {
	document, data := lavaDocument()
	path := writeGLB(test, document, data)
	if _, err := LoadScene(path, lavaExtension()); err != nil {
		test.Fatal(err)
	}
	plain, err := LoadScene(path)
	if err != nil {
		test.Fatal(err)
	}
	if shading := plain.Nodes[0].Mesh.Material.Shading; shading != nil {
		test.Errorf("a scene loaded without the extension has the shading %q", shading.Name)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	read, err := ReadScene(bytes.NewReader(content), lavaExtension())
	if err != nil {
		test.Fatal(err)
	}
	if read.Nodes[0].Mesh.Material.Shading == nil {
		test.Error("ReadScene did not pass the scene to the extension")
	}
}

// An extension's error is the loader's: the scene is not returned, and the error keeps its own
// code. An accessor the extras name badly is invalid-gltf, as the loader's own extras are.
func TestAnExtensionsErrorIsReturnedWithItsCode(test *testing.T) {
	document, data := lavaDocument()
	path := writeGLB(test, document, data)
	refused := failure.Define("lava.too-hot", "the lava is too hot")
	refusing := Extension{Name: "refusing", Material: func(*scene.Material, map[string]any, File) error { return refused }}
	if loaded, err := LoadScene(path, refusing); !errors.Is(err, refused) || loaded != nil {
		test.Errorf("an extension's refusal gave %v and a scene %v", err, loaded != nil)
	}
	document["scenes"].([]any)[0].(map[string]any)["extras"] = map[string]any{"lava": map[string]any{"heights": 1.5}}
	if _, err := LoadScene(writeGLB(test, document, data), lavaExtension()); !errors.Is(err, InvalidGLTF) {
		test.Errorf("an accessor numbered 1.5: %v, not %s", err, InvalidGLTF.Name())
	}
}

// An extension is told each file begins before any of its materials is read, so what it keeps
// for one file starts afresh with the next.
func TestAnExtensionBeginsEachFileBeforeItsMaterials(test *testing.T) {
	document, data := lavaDocument()
	path := writeGLB(test, document, data)
	var calls []string
	recording := Extension{Name: "recording",
		Begin:    func() { calls = append(calls, "begin") },
		Material: func(*scene.Material, map[string]any, File) error { calls = append(calls, "material"); return nil }}
	for range 2 {
		if _, err := LoadScene(path, recording); err != nil {
			test.Fatal(err)
		}
	}
	if want := []string{"begin", "material", "begin", "material"}; !slices.Equal(calls, want) {
		test.Errorf("the extension was called %v, want %v", calls, want)
	}
}

// Extensions run in the order they are passed, at each step: every Begin, then each material
// through every extension, then the scene through every extension. One that refuses a material
// stops the loading there: no extension after it reads that material, and none reads the scene.
func TestExtensionsRunInTheirOrderAndARefusalStopsTheRest(test *testing.T) {
	document, data := lavaDocument()
	path := writeGLB(test, document, data)
	var calls []string
	refused := failure.Define("test.refused", "the test refuses the material")
	refusing := false
	recording := func(name string) Extension {
		return Extension{Name: name,
			Begin: func() { calls = append(calls, name+" begin") },
			Material: func(*scene.Material, map[string]any, File) error {
				calls = append(calls, name+" material")
				if refusing && name == "first" {
					return refused
				}
				return nil
			},
			Scene: func(*scene.Scene, map[string]any, File) error { calls = append(calls, name+" scene"); return nil }}
	}
	first, second := recording("first"), recording("second")
	if _, err := LoadScene(path, first, second); err != nil {
		test.Fatal(err)
	}
	want := []string{"first begin", "second begin", "first material", "second material", "first scene", "second scene"}
	if !slices.Equal(calls, want) {
		test.Errorf("the extensions were called %v, want %v", calls, want)
	}
	calls, refusing = nil, true
	if _, err := LoadScene(path, first, second); !errors.Is(err, refused) {
		test.Fatalf("a refused material gave %v, not the refusal", err)
	}
	if want := []string{"first begin", "second begin", "first material"}; !slices.Equal(calls, want) {
		test.Errorf("with a refusal the extensions were called %v, want %v", calls, want)
	}
}

// A file whose JSON cannot be read never begins: Begin comes once the file is read, before its
// scene is built, so an extension hears nothing of a file the loader refused.
func TestAnExtensionHearsNothingOfAFileThatCannotBeRead(test *testing.T) {
	begun := false
	listening := Extension{Name: "listening", Begin: func() { begun = true }}
	if _, err := ReadScene(strings.NewReader("{not json"), listening); !errors.Is(err, InvalidGLTF) {
		test.Fatalf("a file of broken JSON: %v, not %s", err, InvalidGLTF.Name())
	}
	if begun {
		test.Error("the extension began a file that could not be read")
	}
}
