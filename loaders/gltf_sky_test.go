package loaders

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestASceneFilesSkyExtrasGiveItsSky(test *testing.T) {
	directory := test.TempDir()
	writeTestPanorama(test, filepath.Join(directory, "night.png"))
	document := `{"asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [], "extras": {"environment": {"sky": {
		"stars": {"density": 0.6, "daytimeVisibility": 0.2},
		"moon": {"size": 2, "phase": 0.25},
		"clouds": {"coverage": 0.4},
		"constellations": [{"name": "arc", "stars": [[0, 1, 0], [0.2, 1, 0]], "lines": [[0, 1], [0, 7]]}],
		"nightImage": "night.png"}}}}]}`
	path := filepath.Join(directory, "sky.gltf")
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		test.Fatal(err)
	}
	world, err := LoadScene(path)
	if err != nil {
		test.Fatal(err)
	}
	sky := world.Environment.Sky
	if sky.Stars.Density != 0.6 || sky.Stars.DaytimeVisibility != 0.2 || sky.Clouds.Coverage != 0.4 {
		test.Fatalf("stars or clouds not read: %+v %+v", sky.Stars, sky.Clouds)
	}
	if sky.Moon == nil || sky.Moon.Phase != 0.25 || sky.Moon.AngularSize < 0.034 || sky.Moon.AngularSize > 0.036 {
		test.Fatalf("moon not read: %+v", sky.Moon)
	}
	if len(sky.Constellations) != 1 || len(sky.Constellations[0].Lines) != 2 {
		test.Fatalf("constellations not read: %+v", sky.Constellations)
	}
	if sky.NightImage == nil || sky.NightImage.Equirectangular.Bounds().Dx() != 4 {
		test.Fatalf("night image not loaded")
	}
}

func writeTestPanorama(test *testing.T, path string) {
	panorama := image.NewRGBA(image.Rect(0, 0, 4, 2))
	panorama.Set(1, 1, color.RGBA{255, 255, 255, 255})
	output, err := os.Create(path)
	if err != nil {
		test.Fatal(err)
	}
	defer output.Close()
	if err := png.Encode(output, panorama); err != nil {
		test.Fatal(err)
	}
}

// skySceneNaming writes, in a folder of its own inside parent, a scene whose night sky names
// image, and gives the scene's path.
func skySceneNaming(test *testing.T, parent, image string) string {
	test.Helper()
	folder := filepath.Join(parent, "scene")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		test.Fatal(err)
	}
	document := `{"asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [],
		"extras": {"environment": {"sky": {"nightImage": "` + image + `"}}}}]}`
	path := filepath.Join(folder, "sky.gltf")
	if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
		test.Fatal(err)
	}
	return path
}

// A scene opened with LoadScene is a file the program chose, so it is trusted as far as its
// files go: exporters write "../textures/grass.png" for a picture kept beside the scene's folder,
// and that must be read, as a percent-encoded "%2E%2E/" and a link to it are. A scene read from
// bytes (ReadScene) names no file at all (TestASceneReadFromBytesReadsNoFileItNames): the author
// decided that trust follows who chose the file.
func TestASceneOpenedFromAFileReadsASkyImageOutsideItsFolder(test *testing.T) {
	parent := test.TempDir()
	writeTestPanorama(test, filepath.Join(parent, "outside.png"))
	inside := skySceneNaming(test, parent, "inside.png")
	writeTestPanorama(test, filepath.Join(filepath.Dir(inside), "inside.png"))
	names := []string{"inside.png", "../outside.png", "%2E%2E/outside.png"}
	link := filepath.Join(filepath.Dir(inside), "linked.png")
	if err := os.Symlink(filepath.Join(parent, "outside.png"), link); err == nil {
		names = append(names, "linked.png")
	}
	for _, name := range names {
		world, err := LoadScene(skySceneNaming(test, parent, name))
		if err != nil || world.Environment.Sky.NightImage == nil {
			test.Errorf("%q: the sky image was not read (%v)", name, err)
		}
	}
}

// A scene read from a reader has no folder, so ReadScene refuses a texture's picture in a file
// beside it (uriContent: "use LoadScene"). A sky image is a picture beside the file too, but
// gltf_sky.go reads it through a reader of its own, readImage, which joins the name to no folder
// and so opens it in whatever folder the program runs in: a scene that came over the network
// reads the program's own files. Both pictures beside a file are refused alike.
func TestASkyImageBesideAFileReadFromAReaderIsRefusedAsATexturesIs(test *testing.T) {
	folder := test.TempDir()
	writeTestPanorama(test, filepath.Join(folder, "night.png"))
	test.Chdir(folder)
	document := `{"asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [],
		"extras": {"environment": {"sky": {"nightImage": "night.png"}}}}]}`
	world, err := ReadScene(bytes.NewReader(glbContainer([]byte(document), nil)))
	if !errors.Is(err, NamedFileRefused) {
		read := world != nil && world.Environment.Sky != nil && world.Environment.Sky.NightImage != nil
		test.Errorf("ReadScene gave %v (sky image read from the working folder: %v); want %s, as for a texture", err, read, NamedFileRefused.Name())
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

// A file's text is named in a few words in errors, as a picture in a data URI is
// (TestAPictureInADataURIIsNotQuotedWholeInItsError), whatever part of the file it is: a
// picture's file name, an extension's, an accessor's type, a water variation's count. Each is
// quoted whole today, so a name of 100 KB makes an error of 100 KB, and one read with LoadScene
// twice that (the name, and the path the system could not open).
func TestALongNameInAFileIsNotQuotedWholeInItsError(test *testing.T) {
	test.Skip("hunter: a long file name, extension, accessor type or water count is quoted whole in its error (round 245)")
	long := strings.Repeat("a", 100_000)
	documents := map[string]string{
		"a sky image's file": `{"asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [],
			"extras": {"environment": {"sky": {"nightImage": "` + long + `.png"}}}}]}`,
		"a texture's file": `{"asset": {"version": "2.0"}, "scene": 0,
			"scenes": [{"nodes": [0]}], "nodes": [{"mesh": 0}],
			"meshes": [{"primitives": [{"attributes": {}, "material": 0}]}],
			"materials": [{"pbrMetallicRoughness": {"baseColorTexture": {"index": 0}}}],
			"textures": [{"source": 0}], "images": [{"uri": "` + long + `.png"}]}`,
		"a required extension": `{"asset": {"version": "2.0"}, "extensionsRequired": ["` + long + `"]}`,
		"an accessor's type": `{"asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [0]}], "nodes": [{"mesh": 0}],
			"meshes": [{"primitives": [{"attributes": {"POSITION": 0}}]}],
			"accessors": [{"componentType": 5126, "count": 3, "type": "` + long + `"}]}`,
		"a water variation's columns": `{"asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [], "extras": {"environment":
			{"water": {"level": 1, "variation": {"minimum": [0, 0], "maximum": [1, 1], "columns": "` + long + `", "rows": 1}}}}}]}`,
	}
	for name, document := range documents {
		_, err := ReadScene(bytes.NewReader(glbContainer([]byte(document), nil)))
		if err == nil || len(err.Error()) > len(long)/10 {
			test.Errorf("ReadScene, %s of %d bytes: an error of %d bytes; want a few words", name, len(long), len(fmt.Sprint(err)))
		}
	}
	path := filepath.Join(test.TempDir(), "sky.gltf")
	if err := os.WriteFile(path, []byte(documents["a sky image's file"]), 0o600); err != nil {
		test.Fatal(err)
	}
	if _, err := LoadScene(path); err == nil || len(err.Error()) > len(long)/10 {
		test.Errorf("LoadScene, a sky image's file of %d bytes: an error of %d bytes; want a few words", len(long), len(fmt.Sprint(err)))
	}
}

// ImageNotDecoded is a picture "that is not a PNG or JPEG", and the extras guide says a sky image
// is a PNG or a JPEG, as glTF says a texture's picture is. draw2d decodes GIF too, and the loader
// reads one as a sky and as a texture: a file the guide calls broken loads.
func TestAPictureThatIsNotAPNGOrAJPEGIsImageNotDecoded(test *testing.T) {
	test.Skip("hunter: a GIF reads as a sky image and as a texture, though ImageNotDecoded and the extras guide say only PNG and JPEG do (round 245)")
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
