package loaders

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// texturedGrid is bigGrid with a picture of side pixels in the file, worn by two materials whose
// textures name it with different samplers: the loader reads the picture once, counts its pixels
// against the file's allowance, decodes it and makes both textures, as a scene with a shared
// texture atlas makes them.
func texturedGrid(test testing.TB, gridSide, pictureSide int) (map[string]any, []byte) {
	document, data := bigGrid(gridSide)
	picture := image.NewNRGBA(image.Rect(0, 0, pictureSide, pictureSide))
	for y := range pictureSide {
		for x := range pictureSide {
			picture.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: uint8(x ^ y), A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		test.Fatal(err)
	}
	pictureStart := len(data)
	data = append(data, encoded.Bytes()...)
	document["bufferViews"] = append(document["bufferViews"].([]any),
		map[string]any{"buffer": 0, "byteOffset": pictureStart, "byteLength": encoded.Len()})
	document["buffers"] = []any{map[string]any{"byteLength": len(data)}}
	document["images"] = []any{map[string]any{"bufferView": 4, "mimeType": "image/png"}}
	document["samplers"] = []any{map[string]any{}, map[string]any{"magFilter": 9728, "wrapS": 33071}}
	document["textures"] = []any{map[string]any{"source": 0, "sampler": 0}, map[string]any{"source": 0, "sampler": 1}}
	document["materials"] = []any{
		map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0}}},
		map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 1}}},
	}
	primitive := document["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
	second := map[string]any{"attributes": primitive["attributes"], "indices": primitive["indices"], "material": 1}
	primitive["material"] = 0
	document["meshes"].([]any)[0].(map[string]any)["primitives"] = []any{primitive, second}
	return document, data
}

// BenchmarkLoadingATexturedMesh loads a ground of twenty thousand triangles wearing a picture of
// 1024 × 1024 pixels through two textures: the time goes to reading, counting and decoding the
// picture, which the mesh's size alone does not show.
func BenchmarkLoadingATexturedMesh(benchmark *testing.B) {
	const gridSide, pictureSide = 100, 1024
	document, data := texturedGrid(benchmark, gridSide, pictureSide)
	text, err := json.Marshal(document)
	if err != nil {
		benchmark.Fatal(err)
	}
	path := filepath.Join(benchmark.TempDir(), "textured.glb")
	if err := os.WriteFile(path, glbContainer(text, data), 0o600); err != nil {
		benchmark.Fatal(err)
	}
	world, err := LoadScene(path)
	if err != nil {
		benchmark.Fatal(err)
	}
	first, second := world.Nodes[0].Mesh.Material.Texture, world.Nodes[0].Children[0].Mesh.Material.Texture
	if first == nil || second == nil || first == second || first.Picture != second.Picture {
		benchmark.Fatal("the two materials should wear two textures of one picture")
	}
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for range benchmark.N {
		if _, err := LoadScene(path); err != nil {
			benchmark.Fatal(err)
		}
	}
}
