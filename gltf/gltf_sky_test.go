package gltf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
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
		"constellations": [{"name": "arc", "stars": [[0, 1, 0], [0.2, 1, 0]], "lines": [[0, 1], [1, 0]]}],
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
// beside it (uriContent: "use LoadScene"). A sky image is a picture beside the file too, and
// once had a reader of its own that joined the name to no folder, and so opened it in whatever
// folder the program runs in: a scene that came over the network read the program's own files.
// Both pictures beside a file are refused alike.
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

// A file's text is named in a few words in errors, as a picture in a data URI is
// (TestAPictureInADataURIIsNotQuotedWholeInItsError), whatever part of the file it is: a
// picture's file name, an extension's, an accessor's type. Each is
// quoted whole today, so a name of 100 KB makes an error of 100 KB, and one read with LoadScene
// twice that (the name, and the path the system could not open).
func TestALongNameInAFileIsNotQuotedWholeInItsError(test *testing.T) {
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

// A constellation's line names two of its stars by number, and 1.5 names no star, as a detail
// level's mesh 0.5 names no mesh (partNumber): the file may be refused or the line left out, but
// the line must not be drawn to star 1, which the file never named.
func TestAConstellationLineToAStarNumberThatIsNotWholeIsNotDrawnToTheStarBelow(test *testing.T) {
	directory := test.TempDir()
	document := `{"asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [], "extras": {"environment": {"sky": {
		"constellations": [{"name": "arc", "stars": [[0, 1, 0], [0.2, 1, 0]], "lines": [[0, 1.5]]}]}}}}]}`
	path := filepath.Join(directory, "sky.gltf")
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		test.Fatal(err)
	}
	world, err := LoadScene(path)
	if err != nil {
		return // refused: the line is not drawn
	}
	for _, constellation := range world.Environment.Sky.Constellations {
		if slices.Contains(constellation.Lines, [2]int{0, 1}) {
			test.Errorf("the line [0, 1.5] was read as %v", constellation.Lines)
		}
	}
}

// A constellation's line whose end names a star the constellation does not have, -1 or past its
// last, names nothing, as any number naming a part (partNumber): the file is refused, as one
// whose mesh names a material it lacks is, rather than the line left for the renderer to skip.
func TestAConstellationLineToAStarThatDoesNotExistIsInvalid(test *testing.T) {
	for _, line := range []string{"[0, 7]", "[-1, 1]"} {
		path := filepath.Join(test.TempDir(), "sky.gltf")
		document := `{"asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [], "extras": {"environment": {"sky": {
			"constellations": [{"name": "arc", "stars": [[0, 1, 0], [0.2, 1, 0]], "lines": [` + line + `]}]}}}}]}`
		if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
			test.Fatal(err)
		}
		if _, err := LoadScene(path); !errors.Is(err, InvalidGLTF) {
			test.Errorf("the line %s: %v, not %s", line, err, InvalidGLTF.Name())
		}
	}
}

// A sky's extras may take the moon away ("moon": false) and set how its stars twinkle.
func TestASkysExtrasTakeTheMoonAwayAndSetTheTwinkle(test *testing.T) {
	sky := map[string]any{"moon": false, "stars": map[string]any{"twinkle": 0.7}}
	document := map[string]any{"asset": map[string]any{"version": "2.0"}, "scene": 0,
		"scenes": []any{map[string]any{"nodes": []any{}, "extras": map[string]any{"environment": map[string]any{"sky": sky}}}}}
	world, err := LoadScene(writeGLB(test, document, nil))
	if err != nil {
		test.Fatal(err)
	}
	if read := world.Environment.Sky; read.Moon != nil || read.Stars.Twinkle != 0.7 {
		test.Errorf("the sky has the moon %+v and stars that twinkle %v; want no moon and 0.7", read.Moon, read.Stars.Twinkle)
	}
}
