package loaders

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// twoPixelPNG is a PNG of two pixels, red then blue.
func twoPixelPNG(test testing.TB) []byte {
	test.Helper()
	picture := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	picture.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	picture.SetNRGBA(1, 0, color.NRGBA{0, 0, 255, 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		test.Fatal(err)
	}
	return encoded.Bytes()
}

// texturedTriangle is a document of a triangle with UVs and two materials that share one texture,
// clamped and sharp, whose picture is given by image (embedded or by URI).
func texturedTriangle(uvs []byte, positions []byte, image map[string]any) map[string]any {
	textured := map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0}}}
	return map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0, 1}}},
		"nodes":  []any{map[string]any{"name": "first", "mesh": 0}, map[string]any{"name": "second", "mesh": 1}},
		"meshes": []any{
			map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0, "TEXCOORD_0": 1}, "material": 0}}},
			map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0, "TEXCOORD_0": 1}, "material": 1}}},
		},
		"materials": []any{textured, textured},
		"textures":  []any{map[string]any{"source": 0, "sampler": 0}},
		"samplers":  []any{map[string]any{"magFilter": 9728, "wrapS": 33071, "wrapT": 33071}},
		"images":    []any{image},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": 3, "type": "VEC2"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": len(positions)},
			map[string]any{"buffer": 0, "byteOffset": len(positions), "byteLength": len(uvs)},
			map[string]any{"buffer": 0, "byteOffset": len(positions) + len(uvs), "byteLength": 0},
		},
		"buffers": []any{map[string]any{"byteLength": 0}},
	}
}

func checkTexturedTriangle(test *testing.T, loaded *scene.Scene) {
	test.Helper()
	first, second := loaded.Nodes[0].Mesh, loaded.Nodes[1].Mesh
	if !slices.Equal(first.UVs, []float32{0, 0, 1, 0, 0, 1}) {
		test.Errorf("UVs %v, wanted the file's TEXCOORD_0", first.UVs)
	}
	texture := first.Material.Texture
	if texture == nil || texture.Picture == nil {
		test.Fatalf("no texture on %+v", first.Material)
	}
	if width, height := texture.Picture.Size(); width != 2 || height != 1 || texture.Picture.Pixels.NRGBAAt(1, 0).B != 255 {
		test.Errorf("the picture is %d × %d, its second pixel %v", width, height, texture.Picture.Pixels.NRGBAAt(1, 0))
	}
	if texture.Wrap != scene.Clamp || !texture.Sharp {
		test.Errorf("wrap %v and sharp %v, wanted the sampler's clamp and nearest", texture.Wrap, texture.Sharp)
	}
	if second.Material.Texture != texture {
		test.Error("two materials of one texture got two textures")
	}
}

func TestATexturedGLBGivesUVsAndOneSharedTexture(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	uvs := littleEndianFloats(0, 0, 1, 0, 0, 1)
	picture := twoPixelPNG(test)
	document := texturedTriangle(uvs, positions, map[string]any{"bufferView": 2, "mimeType": "image/png"})
	document["bufferViews"].([]any)[2].(map[string]any)["byteLength"] = len(picture)
	binaryData := append(append(append([]byte{}, positions...), uvs...), picture...)
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	content, err := os.ReadFile(writeGLB(test, document, binaryData))
	if err != nil {
		test.Fatal(err)
	}
	loaded, err := ReadScene(bytes.NewReader(content))
	if err != nil {
		test.Fatal(err)
	}
	checkTexturedTriangle(test, loaded)
}

func TestATexturesPictureIsReadBesideTheFile(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	uvs := littleEndianFloats(0, 0, 1, 0, 0, 1)
	document := texturedTriangle(uvs, positions, map[string]any{"uri": "stones.png"})
	binaryData := append(append([]byte{}, positions...), uvs...)
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	path := writeGLB(test, document, binaryData)
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "stones.png"), twoPixelPNG(test), 0o644); err != nil {
		test.Fatal(err)
	}
	loaded, err := LoadScene(path)
	if err != nil {
		test.Fatal(err)
	}
	checkTexturedTriangle(test, loaded)
	content, _ := os.ReadFile(path)
	if _, err := ReadScene(bytes.NewReader(content)); err == nil {
		test.Error("ReadScene read a picture beside a file it has no folder for")
	}
}

// Two textures may name one image with different samplers (the same bark, sharp up close and
// smooth far away). The image is decoded once and both textures share its picture: the scene holds
// one copy of its pixels, under one ID. (A renderer may still upload it once for each sampling.)
func TestTwoTexturesOfOneImageShareItsPicture(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	uvs := littleEndianFloats(0, 0, 1, 0, 0, 1)
	picture := twoPixelPNG(test)
	document := texturedTriangle(uvs, positions, map[string]any{"bufferView": 2, "mimeType": "image/png"})
	document["textures"] = []any{map[string]any{"source": 0, "sampler": 0}, map[string]any{"source": 0}}
	smooth := map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 1}}}
	document["materials"].([]any)[1] = smooth
	document["bufferViews"].([]any)[2].(map[string]any)["byteLength"] = len(picture)
	binaryData := append(append(append([]byte{}, positions...), uvs...), picture...)
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	content, err := os.ReadFile(writeGLB(test, document, binaryData))
	if err != nil {
		test.Fatal(err)
	}
	loaded, err := ReadScene(bytes.NewReader(content))
	if err != nil {
		test.Fatal(err)
	}
	sharp, soft := loaded.Nodes[0].Mesh.Material.Texture, loaded.Nodes[1].Mesh.Material.Texture
	if sharp == soft || !sharp.Sharp || soft.Sharp {
		test.Fatalf("textures %+v and %+v; want two, sharp and smooth", sharp, soft)
	}
	if sharp.Picture != soft.Picture {
		test.Error("two textures of one image decoded it twice")
	}
}

// A texture transform moves UVs as KHR_texture_transform's matrix does, offset × rotation × scale:
// (1, 0) scaled by 2 along u, turned a quarter, and moved by (0.5, 0.5) lands at (0.5, -1.5).
func TestATextureTransformScalesTurnsAndMovesTheUVs(test *testing.T) {
	transform := &gltfTextureTransform{Offset: [2]float32{0.5, 0.5}, Rotation: math.Pi / 2, Scale: &[2]float32{2, 1}}
	uvs := []float32{1, 0}
	transform.apply(uvs)
	if math.Abs(float64(uvs[0])-0.5) > 1e-6 || math.Abs(float64(uvs[1])+1.5) > 1e-6 {
		test.Errorf("(1, 0) moved to %v, want (0.5, -1.5)", uvs)
	}
}

// A texture transform's texCoord overrides the texture's own, as KHR_texture_transform says.
func TestATextureTransformsTexCoordOverridesTheTexturesOwn(test *testing.T) {
	second := 1
	usage := gltfTextureUsage{TextureCoordinates: 0}
	if got := usage.uvSet(); got != 0 {
		test.Errorf("a texture on the first set reads set %d", got)
	}
	usage.Extensions.Transform = &gltfTextureTransform{TextureCoordinates: &second}
	if got := usage.uvSet(); got != 1 {
		test.Errorf("a transform naming set 1 reads set %d", got)
	}
}
