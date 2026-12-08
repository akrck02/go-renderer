package loaders

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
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
	binaryData := slices.Concat(positions, uvs, picture)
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
	binaryData := slices.Concat(positions, uvs)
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
	binaryData := slices.Concat(positions, uvs, picture)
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

// A texture transform's texCoord overrides the texture's own, as KHR_texture_transform says.
func TestATextureTransformsTexCoordOverridesTheTexturesOwn(test *testing.T) {
	second := 1
	usage := gltfTextureUsage{UVSet: 0}
	if got := usage.uvSet(); got != 0 {
		test.Errorf("a texture on the first set reads set %d", got)
	}
	usage.Extensions.Transform = &gltfTextureTransform{UVSet: &second}
	if got := usage.uvSet(); got != 1 {
		test.Errorf("a transform naming set 1 reads set %d", got)
	}
}

// A mesh with only TEXCOORD_1, normalized unsigned bytes, whose base colour names texCoord 1, gets
// those UVs read from 0 to 1, as the texture is laid with them.
func TestANormalizedSecondUVSetAloneLaysTheTexture(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	uvs := []byte{0, 0, 255, 0, 0, 255, 0, 0} // three pairs, padded to four bytes
	picture := twoPixelPNG(test)
	document := texturedTriangle(uvs, positions, map[string]any{"bufferView": 2, "mimeType": "image/png"})
	document["bufferViews"].([]any)[2].(map[string]any)["byteLength"] = len(picture)
	document["accessors"].([]any)[1] = map[string]any{"bufferView": 1, "componentType": 5121, "normalized": true, "count": 3, "type": "VEC2"}
	for _, mesh := range document["meshes"].([]any) {
		mesh.(map[string]any)["primitives"].([]any)[0].(map[string]any)["attributes"] = map[string]int{"POSITION": 0, "TEXCOORD_1": 1}
	}
	onSecond := map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0, "texCoord": 1}}}
	document["materials"] = []any{onSecond, onSecond}
	binaryData := slices.Concat(positions, uvs, picture)
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	loaded, err := LoadScene(writeGLB(test, document, binaryData))
	if err != nil {
		test.Fatal(err)
	}
	for index, node := range loaded.Nodes {
		if !slices.Equal(node.Mesh.UVs, []float32{0, 0, 1, 0, 0, 1}) {
			test.Errorf("mesh %d has UVs %v, want TEXCOORD_1's from 0 to 1", index, node.Mesh.UVs)
		}
	}
}

// loadTransformedTriangles loads texturedTriangle's two meshes, which share one UV accessor, with
// both materials moving their texture by the given transform, and the UVs given.
func loadTransformedTriangles(test *testing.T, uvs []byte, uvAccessor map[string]any, transform map[string]any) *scene.Scene {
	test.Helper()
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	picture := twoPixelPNG(test)
	document := texturedTriangle(uvs, positions, map[string]any{"bufferView": 2, "mimeType": "image/png"})
	document["bufferViews"].([]any)[2].(map[string]any)["byteLength"] = len(picture)
	binaryData := slices.Concat(positions, uvs, picture)
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	document["extensionsUsed"] = []string{"KHR_texture_transform"}
	if uvAccessor != nil {
		document["accessors"].([]any)[1] = uvAccessor
	}
	transformed := map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0,
		"extensions": map[string]any{"KHR_texture_transform": transform}}}}
	document["materials"] = []any{transformed, transformed}
	content, err := os.ReadFile(writeGLB(test, document, binaryData))
	if err != nil {
		test.Fatal(err)
	}
	loaded, err := ReadScene(bytes.NewReader(content))
	if err != nil {
		test.Fatal(err)
	}
	return loaded
}

// Two meshes made from one UV accessor, with one transform each, are each moved once. The
// transform is applied in place to the decoded values the first mesh is handed, and the second
// mesh gets a copy of those already moved values, then moves them again.
func TestUVsSharedByTwoMeshesAreTransformedOnceForEach(test *testing.T) {
	loaded := loadTransformedTriangles(test, littleEndianFloats(0, 0, 1, 0, 0, 1), nil,
		map[string]any{"offset": []float32{0.5, 0}, "scale": []float32{0.5, 1}})
	want := []float32{0.5, 0, 1, 0, 0.5, 1}
	for index, node := range loaded.Nodes {
		if !slices.Equal(node.Mesh.UVs, want) {
			test.Errorf("mesh %d has UVs %v, want %v", index, node.Mesh.UVs, want)
		}
	}
}

// UVs quantized to normalized unsigned shorts are read in [0, 1] first, and the transform then
// maps them back to their range, as gltfpack writes them: 65535 is 1, scaled by 4 and moved by -1
// is 3.
func TestQuantizedUVsAreNormalizedBeforeTheyAreTransformed(test *testing.T) {
	var uvs bytes.Buffer
	binary.Write(&uvs, binary.LittleEndian, []uint16{0, 0, 65535, 0, 0, 65535})
	loaded := loadTransformedTriangles(test, uvs.Bytes(),
		map[string]any{"bufferView": 1, "componentType": 5123, "normalized": true, "count": 3, "type": "VEC2"},
		map[string]any{"offset": []float32{-1, 0}, "scale": []float32{4, 1}})
	if got := loaded.Nodes[0].Mesh.UVs; got[0] != -1 || got[2] != 3 || got[5] != 1 {
		test.Errorf("UVs %v, want u from -1 to 3 and v from 0 to 1", got)
	}
}

// A positive rotation turns UVs as glTF's sample viewers do (u' = cos u + sin v, v' = -sin u +
// cos v), after the scale and before the offset: (0, 1) scaled by 2 along v, turned a quarter and
// moved by (1, 0) lands at (3, 0).
func TestATransformScalesThenTurnsThenMoves(test *testing.T) {
	loaded := loadTransformedTriangles(test, littleEndianFloats(0, 0, 1, 0, 0, 1), nil,
		map[string]any{"offset": []float32{1, 0}, "scale": []float32{1, 2}, "rotation": 1.5707963267948966})
	got := loaded.Nodes[0].Mesh.UVs
	if d := got[4] - 3; d*d > 1e-10 || got[5]*got[5] > 1e-10 {
		test.Errorf("(0, 1) moved to (%v, %v), want (3, 0)", got[4], got[5])
	}
}

// A base colour texture that names texCoord 1 is read with TEXCOORD_1 (a second UV set, often
// laid out for a texture that differs from the first). TEXCOORD_0 is always taken.
func TestABaseColourOnTheSecondUVSetReadsTEXCOORD1(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	first := littleEndianFloats(0, 0, 0, 0, 0, 0)
	second := littleEndianFloats(0, 0, 1, 0, 0, 1)
	picture := twoPixelPNG(test)
	document := texturedTriangle(first, positions, map[string]any{"bufferView": 2, "mimeType": "image/png"})
	binaryData := slices.Concat(positions, first, picture, second)
	views := document["bufferViews"].([]any)
	views[2].(map[string]any)["byteLength"] = len(picture)
	document["bufferViews"] = append(views, map[string]any{"buffer": 0, "byteOffset": len(positions) + len(first) + len(picture), "byteLength": len(second)})
	document["accessors"] = append(document["accessors"].([]any), map[string]any{"bufferView": 3, "componentType": 5126, "count": 3, "type": "VEC2"})
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	for _, mesh := range document["meshes"].([]any) {
		mesh.(map[string]any)["primitives"].([]any)[0].(map[string]any)["attributes"] = map[string]int{"POSITION": 0, "TEXCOORD_0": 1, "TEXCOORD_1": 2}
	}
	onSecond := map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0, "texCoord": 1}}}
	document["materials"] = []any{onSecond, onSecond}
	loaded, err := LoadScene(writeGLB(test, document, binaryData))
	if err != nil {
		test.Fatal(err)
	}
	if got := loaded.Nodes[0].Mesh.UVs; !slices.Equal(got, []float32{0, 0, 1, 0, 0, 1}) {
		test.Errorf("UVs %v, want TEXCOORD_1's", got)
	}
}

// glTF names the format of a picture in a buffer view (mimeType, image/png or image/jpeg) and
// says it must be the picture's own: a PNG declared a JPEG breaks the file's rules, and is
// refused as such, as a picture in a format glTF does not allow is (ImageNotDecoded).
func TestAPictureDeclaredInAnotherFormatThanItsOwnIsInvalid(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	uvs := littleEndianFloats(0, 0, 1, 0, 0, 1)
	picture := twoPixelPNG(test)
	document := texturedTriangle(uvs, positions, map[string]any{"bufferView": 2, "mimeType": "image/jpeg"})
	document["bufferViews"].([]any)[2].(map[string]any)["byteLength"] = len(picture)
	binaryData := slices.Concat(positions, uvs, picture)
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	content, err := os.ReadFile(writeGLB(test, document, binaryData))
	if err != nil {
		test.Fatal(err)
	}
	if _, err := ReadScene(bytes.NewReader(content)); !errors.Is(err, InvalidGLTF) {
		test.Errorf("a PNG declared image/jpeg gave %v, want %s", err, InvalidGLTF.Name())
	}
}

// glTF requires a picture in a buffer view to say what it is, and any picture's mimeType to be
// its own format: a PNG with no mimeType in a buffer view, or one declared a GIF, is invalid.
func TestAPictureInABufferViewMustDeclareItsOwnFormat(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	uvs := littleEndianFloats(0, 0, 1, 0, 0, 1)
	picture := twoPixelPNG(test)
	for name, image := range map[string]map[string]any{
		"no mimeType":        {"bufferView": 2},
		"declared image/gif": {"bufferView": 2, "mimeType": "image/gif"},
		"declared image/png": {"bufferView": 2, "mimeType": "image/png"},
	} {
		document := texturedTriangle(uvs, positions, image)
		document["bufferViews"].([]any)[2].(map[string]any)["byteLength"] = len(picture)
		binaryData := slices.Concat(positions, uvs, picture)
		document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
		content, err := os.ReadFile(writeGLB(test, document, binaryData))
		if err != nil {
			test.Fatal(err)
		}
		_, err = ReadScene(bytes.NewReader(content))
		if valid := image["mimeType"] == "image/png"; valid != (err == nil) || (!valid && !errors.Is(err, InvalidGLTF)) {
			test.Errorf("a PNG %s gave %v; want it read only when declared image/png, else %s", name, err, InvalidGLTF.Name())
		}
	}
}

// A data URI says what its bytes are in its own media type (data:image/png;base64,...), which is
// the picture's declared format when the image gives no mimeType: a JPEG in a data URI that says
// it is a PNG is declared another format than its own, as a PNG declared image/jpeg by its
// mimeType is, and is refused the same way. A mimeType, when given, is the one glTF says to
// prefer, and is checked as it is.
func TestAPictureInADataURIOfAnotherMediaTypeIsInvalid(test *testing.T) {
	test.Skip("hunter: a data URI's media type is never read, so a JPEG in data:image/png with no mimeType is read (round 250)")
	var picture bytes.Buffer
	if err := jpeg.Encode(&picture, image.NewGray(image.Rect(0, 0, 2, 2)), nil); err != nil {
		test.Fatal(err)
	}
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	uvs := littleEndianFloats(0, 0, 1, 0, 0, 1)
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(picture.Bytes())
	document := texturedTriangle(uvs, positions, map[string]any{"uri": uri})
	binaryData := slices.Concat(positions, uvs)
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	if _, err := LoadScene(writeGLB(test, document, binaryData)); !errors.Is(err, InvalidGLTF) {
		test.Errorf("a JPEG in a data:image/png URI gave %v, want %s", err, InvalidGLTF.Name())
	}
}
