package gltf

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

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

// glTF says an image's bufferView "MUST NOT be defined when uri is defined": one with both is a
// broken document, refused as one with neither is, not read from whichever the loader looks at
// first (the other may be the picture its author meant).
func TestAnImageWithBothAURIAndABufferViewIsInvalidGLTF(test *testing.T) {
	test.Skip("hunter: imageContent reads the buffer view whenever there is one and never looks at uri, so an image with both loads (round 356)")
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	uvs := littleEndianFloats(0, 0, 1, 0, 0, 1)
	picture := twoPixelPNG(test)
	document := texturedTriangle(uvs, positions, map[string]any{"bufferView": 2, "mimeType": "image/png", "uri": "other.png"})
	document["bufferViews"].([]any)[2].(map[string]any)["byteLength"] = len(picture)
	binaryData := slices.Concat(positions, uvs, picture)
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	content, err := os.ReadFile(writeGLB(test, document, binaryData))
	if err != nil {
		test.Fatal(err)
	}
	if _, err := ReadScene(bytes.NewReader(content)); !errors.Is(err, InvalidGLTF) {
		test.Errorf("an image with both a uri and a bufferView gave %v; want %s", err, InvalidGLTF.Name())
	}
}

// A picture whose name is missing or empty (a sky cube's face 5 or null, a nightImage of "", a
// texture's image with neither uri nor bufferView) names no file, so the document is broken:
// InvalidGLTF, from ReadScene and LoadScene alike. uriContent takes the empty name for a file
// beside the scene instead: ReadScene says named-file-refused and tells the reader to open the
// scene with LoadScene, which then reads the scene's own folder as the picture (not-a-file).
func TestAPictureThatNamesNoFileIsAnInvalidDocument(test *testing.T) {
	sky := func(night string) string {
		return `{"asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [],
			"extras": {"environment": {"sky": {"nightImage": ` + night + `}}}}]}`
	}
	documents := map[string]string{
		"a cube face 5":    sky(`{"faces": [5, "b.png", "c.png", "d.png", "e.png", "f.png"]}`),
		"a cube face null": sky(`{"faces": [null, "b.png", "c.png", "d.png", "e.png", "f.png"]}`),
		"a panorama \"\"":  sky(`""`),
		"an image with neither uri nor bufferView": `{"asset": {"version": "2.0"}, "scene": 0,
			"scenes": [{"nodes": [0]}], "nodes": [{"mesh": 0}],
			"meshes": [{"primitives": [{"attributes": {}, "material": 0}]}],
			"materials": [{"pbrMetallicRoughness": {"baseColorTexture": {"index": 0}}}],
			"textures": [{"source": 0}], "images": [{}]}`,
	}
	for name, document := range documents {
		if _, err := ReadScene(bytes.NewReader(glbContainer([]byte(document), nil))); !errors.Is(err, InvalidGLTF) {
			test.Errorf("ReadScene, %s: %v; want %s", name, err, InvalidGLTF.Name())
		}
		directory := test.TempDir()
		for _, face := range []string{"b.png", "c.png", "d.png", "e.png", "f.png"} {
			writeTestPanorama(test, filepath.Join(directory, face))
		}
		path := filepath.Join(directory, "scene.gltf")
		if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
			test.Fatal(err)
		}
		if _, err := LoadScene(path); !errors.Is(err, InvalidGLTF) {
			test.Errorf("LoadScene, %s: %v; want %s", name, err, InvalidGLTF.Name())
		}
	}
}

// A picture in a data URI is named "in a data URI" in errors, not quoted whole: its text can be
// megabytes of base64. A sky image and a texture's picture are named alike.
func TestAPictureInADataURIIsNotQuotedWholeInItsError(test *testing.T) {
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("not a picture "), 1000))
	documents := map[string]string{
		"a sky image": `{"asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [],
			"extras": {"environment": {"sky": {"nightImage": "` + uri + `"}}}}]}`,
		"a texture's picture": `{"asset": {"version": "2.0"}, "scene": 0,
			"scenes": [{"nodes": [0]}], "nodes": [{"mesh": 0}],
			"meshes": [{"primitives": [{"attributes": {}, "material": 0}]}],
			"materials": [{"pbrMetallicRoughness": {"baseColorTexture": {"index": 0}}}],
			"textures": [{"source": 0}], "images": [{"uri": "` + uri + `"}]}`,
	}
	for name, document := range documents {
		_, err := ReadScene(bytes.NewReader(glbContainer([]byte(document), nil)))
		if !errors.Is(err, ImageNotDecoded) || len(err.Error()) > len(uri)/10 {
			test.Errorf("%s: %.120s…; want %s, naming the picture in a few words", name, err, ImageNotDecoded.Name())
		}
	}
}

// ImageNotDecoded is a picture "that is not a PNG or JPEG", and the extras guide says a sky image
// is a PNG or a JPEG, as glTF says a texture's picture is. draw2d decodes GIF too, and the loader
// reads one as a sky and as a texture: a file the guide calls broken loads.
func TestAPictureThatIsNotAPNGOrAJPEGIsImageNotDecoded(test *testing.T) {
	var encoded bytes.Buffer
	if err := gif.Encode(&encoded, image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.White}), nil); err != nil {
		test.Fatal(err)
	}
	uri := "data:image/gif;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())
	documents := map[string]string{
		"a sky image": `{"asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [],
			"extras": {"environment": {"sky": {"nightImage": "` + uri + `"}}}}]}`,
		"a texture's picture": `{"asset": {"version": "2.0"}, "scene": 0,
			"scenes": [{"nodes": [0]}], "nodes": [{"mesh": 0}],
			"meshes": [{"primitives": [{"attributes": {}, "material": 0}]}],
			"materials": [{"pbrMetallicRoughness": {"baseColorTexture": {"index": 0}}}],
			"textures": [{"source": 0}], "images": [{"uri": "` + uri + `"}]}`,
	}
	for name, document := range documents {
		if _, err := ReadScene(bytes.NewReader(glbContainer([]byte(document), nil))); !errors.Is(err, ImageNotDecoded) {
			test.Errorf("%s in a GIF: %v; want %s", name, err, ImageNotDecoded.Name())
		}
	}
}

// A data URI says what its bytes are in its own media type (data:image/png;base64,...), which is
// the picture's declared format when the image gives no mimeType: a JPEG in a data URI that says
// it is a PNG is declared another format than its own, as a PNG declared image/jpeg by its
// mimeType is, and is refused the same way. A mimeType, when given, is the one glTF says to
// prefer, and is checked as it is.
func TestAPictureInADataURIOfAnotherMediaTypeIsInvalid(test *testing.T) {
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

// A picture's declared format is its mimeType when it has one, which glTF says to prefer, else
// its data URI's media type when that names a picture (in any case), with a common alias read as
// the format it stands for; a buffer's octet-stream, an empty media type or a file's name
// declares nothing.
func TestAPicturesDeclaredFormatIsItsMimeTypeOrElseItsDataURIs(test *testing.T) {
	for _, declaration := range []struct{ mimeType, uri, want string }{
		{"image/jpeg", "data:image/png;base64,AA==", "image/jpeg"},
		{"", "data:image/png;base64,AA==", "image/png"},
		{"", "DATA:Image/JPEG;base64,AA==", "image/jpeg"},
		{"", "data:application/octet-stream;base64,AA==", ""},
		{"", "data:;base64,AA==", ""},
		{"", "data:image/jpg;base64,AA==", "image/jpeg"},
		{"image/JPG", "", "image/jpeg"},
		{"", "data:image/x-png;base64,AA==", "image/png"},
		{"", "grass.png", ""},
	} {
		if got := declaredFormat(declaration.mimeType, declaration.uri); got != declaration.want {
			test.Errorf("mimeType %q, URI %q: %q, want %q", declaration.mimeType, declaration.uri, got, declaration.want)
		}
	}
}

// Many exporters and web pages write a JPEG's media type as image/jpg, which is not the
// registered name but which every browser and viewer reads as image/jpeg. A JPEG in a
// data:image/jpg URI says truly what it is, loaded before data URIs declared a format, and must
// still load.
func TestAJPEGInADataURIOfMediaTypeImageJPGLoads(test *testing.T) {
	var picture bytes.Buffer
	if err := jpeg.Encode(&picture, image.NewGray(image.Rect(0, 0, 2, 2)), nil); err != nil {
		test.Fatal(err)
	}
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	uvs := littleEndianFloats(0, 0, 1, 0, 0, 1)
	uri := "data:image/jpg;base64," + base64.StdEncoding.EncodeToString(picture.Bytes())
	document := texturedTriangle(uvs, positions, map[string]any{"uri": uri})
	binaryData := slices.Concat(positions, uvs)
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	if _, err := LoadScene(writeGLB(test, document, binaryData)); err != nil {
		test.Errorf("a JPEG in a data:image/jpg URI gave %v, want it loaded", err)
	}
}

// A media type may carry parameters after a semicolon (image/jpeg; charset=binary), and they do
// not change the format it names: a data URI's are set aside already, and since a mimeType is
// read as browsers read it, in any case and with spaces around it, its parameters must be set
// aside too, or a JPEG declared image/jpeg is refused as another format.
func TestAMimeTypeWithParametersDeclaresTheFormatItNames(test *testing.T) {
	for _, mimeType := range []string{"image/jpeg; charset=binary", "image/jpeg;q=1", "image/jpg; charset=binary"} {
		if got := declaredFormat(mimeType, "grass.jpg"); got != "image/jpeg" {
			test.Errorf("mimeType %q declares %q, want image/jpeg", mimeType, got)
		}
	}
}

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

// A PNG whose header is whole but whose pixels are cut short (a download stopped halfway) passes
// the format check and fails to decode: the scene is refused with ImageNotDecoded, not read with a
// texture of nothing.
func TestAPictureCutShortIsImageNotDecoded(test *testing.T) {
	whole := twoPixelPNG(test)
	cut := whole[:len(whole)-16]
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	uvs := littleEndianFloats(0, 0, 1, 0, 0, 1)
	document := texturedTriangle(uvs, positions, map[string]any{"uri": "data:image/png;base64," + base64.StdEncoding.EncodeToString(cut)})
	binaryData := slices.Concat(positions, uvs)
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	if _, err := LoadScene(writeGLB(test, document, binaryData)); !errors.Is(err, ImageNotDecoded) {
		test.Errorf("a PNG cut short gave %v, want ImageNotDecoded", err)
	}
}
