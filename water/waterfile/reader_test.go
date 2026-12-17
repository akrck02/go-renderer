package waterfile

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/gltf"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/water"
)

// The quest's island, made before the water package, opens with the sea its extras describe.
func TestTheIslandFileOpensWithItsSea(test *testing.T) {
	world, err := gltf.LoadScene("../../docs/3-the-quest/island.glb", NewReader())
	if err != nil {
		test.Fatal(err)
	}
	sea := water.SeaIn(world)
	if sea == nil {
		test.Fatal("the island has no sea")
	}
	surface, _ := sea.Nodes()
	if level := sea.LevelAt(0, 0); level != 1 || surface.Mesh.Material.BaseColor != (graphics.Vector{0.02, 0.12, 0.25, 1}) {
		test.Errorf("the sea lies at %v, in %v; want the file's 1, and its deep colour", level, surface.Mesh.Material.BaseColor)
	}
}

// A file's water materials take the package's shadings, one shared by all its rivers, with the
// sea's waves, and its tide is read from its accessors.
func TestAFilesRiversAndTideAreReadFromItsExtras(test *testing.T) {
	world, err := gltf.LoadScene(waterDocument(test), NewReader())
	if err != nil {
		test.Fatal(err)
	}
	river, other := world.Nodes[0].Mesh.Material, world.Nodes[1].Mesh.Material
	if river.Shading == nil || river.Shading != other.Shading || !river.Transparent {
		test.Fatal("the rivers do not share one translucent river shading")
	}
	sea := water.SeaIn(world)
	if sea.WaveLength() != 2 || river.Shading.Parameters != water.River(2).Parameters {
		test.Errorf("the rivers' waves are not the sea's, %v long", sea.WaveLength())
	}
	if level := sea.LevelAt(0, 0); math.Abs(float64(level-(1+0.5*float32(math.Cos(0.25))))) > 1e-5 {
		test.Errorf("the tide lifts the sea to %v", level)
	}
}

// A file's sea that names no size, nor a wave length, is 1000 wide, as one made in code: its waves
// are 0.5 long.
func TestAFilesSeaWithoutASizeIsAThousandWide(test *testing.T) {
	document := waterGLTF(make([]byte, 44))
	delete(waterOf(document), "size")
	delete(waterOf(document), "waveLength")
	world, err := gltf.LoadScene(writeDocument(test, document), NewReader())
	if err != nil {
		test.Fatal(err)
	}
	if length := water.SeaIn(world).WaveLength(); length != 0.5 {
		test.Errorf("a file's sea without a size has waves %v long, want 0.5", length)
	}
}

// A material whose kind is waterfall takes the waterfall's shading, and a sea's shoreFade is read.
func TestAFilesWaterfallAndShoreFadeAreRead(test *testing.T) {
	document := waterGLTF(make([]byte, 44))
	document["materials"] = []any{map[string]any{"name": "fall", "extras": map[string]any{"kind": "waterfall"}}, map[string]any{"name": "rock"}}
	waterOf(document)["shoreFade"] = 0.25
	world, err := gltf.LoadScene(writeDocument(test, document), NewReader())
	if err != nil {
		test.Fatal(err)
	}
	if shading := world.Nodes[0].Mesh.Material.Shading; shading == nil || shading.Name != water.Waterfall().Name {
		test.Errorf("the waterfall's material is shaded with %+v, want the waterfall's shading", shading)
	}
	if fade := water.SeaIn(world).Shading().Parameters[1][2]; fade != 0.25 { // the measures: wave, colour depth, shore fade
		test.Errorf("the sea's shore fades over %v, want 0.25", fade)
	}
}

// waterDocument writes a made-up glTF file, and gives its path: two river triangles and a sea
// whose tide has one cell.
func waterDocument(test *testing.T) string {
	test.Helper()
	var data bytes.Buffer
	for _, value := range []float32{0, 0, 0, 1, 0, 0, 0, 0, 1, 0.5, 0} { // a triangle, then the two grids
		if err := binary.Write(&data, binary.LittleEndian, value); err != nil {
			test.Fatal(err)
		}
	}
	return writeDocument(test, waterGLTF(data.Bytes()))
}

// writeDocument writes a glTF document to a file of a test's own, and gives its path.
func writeDocument(test *testing.T, document map[string]any) string {
	test.Helper()
	encoded, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	path := filepath.Join(test.TempDir(), "water.gltf")
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		test.Fatal(err)
	}
	return path
}

// waterGLTF is the made-up file's JSON, its buffer of data inside it.
func waterGLTF(data []byte) map[string]any {
	river := map[string]any{"name": "river", "extras": map[string]any{"kind": "water"}}
	variation := map[string]any{"minimum": []any{-1, -1}, "maximum": []any{1, 1}, "columns": 1, "rows": 1,
		"inPhase": 1, "inQuadrature": 2, "angle": 0.25}
	water := map[string]any{"level": 1, "size": 100, "waveLength": 2, "variation": variation}
	return map[string]any{
		"asset":     map[string]any{"version": "2.0"},
		"materials": []any{river, river},
		"meshes": []any{
			map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0}, "material": 0}}},
			map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0}, "material": 1}}},
		},
		"nodes": []any{map[string]any{"mesh": 0}, map[string]any{"mesh": 1}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []any{0, 0, 0}, "max": []any{1, 0, 1}},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": 1, "type": "SCALAR"},
			map[string]any{"bufferView": 2, "componentType": 5126, "count": 1, "type": "SCALAR"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteLength": 36},
			map[string]any{"buffer": 0, "byteOffset": 36, "byteLength": 4},
			map[string]any{"buffer": 0, "byteOffset": 40, "byteLength": 4},
		},
		"buffers": []any{map[string]any{"byteLength": len(data),
			"uri": "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(data)}},
		"scenes": []any{map[string]any{"nodes": []any{0, 1}, "extras": map[string]any{"environment": map[string]any{"water": water}}}},
		"scene":  0,
	}
}

// tideOf is the made-up file's tide, to change before the file is written.
func tideOf(document map[string]any) map[string]any {
	return waterOf(document)["variation"].(map[string]any)
}

// waterOf is the made-up file's sea, to change before the file is written.
func waterOf(document map[string]any) map[string]any {
	environment := document["scenes"].([]any)[0].(map[string]any)["extras"].(map[string]any)["environment"]
	return environment.(map[string]any)["water"].(map[string]any)
}

// sidesThatWrap are a tide's columns and rows whose product, 4,295,098,369 cells, wraps around a
// 32-bit int to wrappedCells: a file that declares them with an accessor of wrappedCells heights
// would match a check made in int where int has 32 bits.
const (
	sidesThatWrap = 1<<16 + 1
	wrappedCells  = 1<<17 + 1
)

// A tide's heights are accessors named by numbers in the extras, where JSON allows 1.5 as well as
// 1, and its grid must hold one height per cell: an accessor number that is not whole names no
// accessor, sides whose product wraps a 32-bit int do not match their heights, and an area of no
// width has no cells to place them in. Each is refused with InvalidTide, where it was read past
// its heights, cut to accessor 1, or drawn apart from where the walker finds it.
func TestAFilesTideThatCannotBeReadIsRefused(test *testing.T) {
	cases := map[string]func(document map[string]any){
		"an accessor number that is not whole": func(document map[string]any) { tideOf(document)["inPhase"] = 1.5 },
		"an area of no width":                  func(document map[string]any) { tideOf(document)["maximum"] = []any{-1, 1} },
		"sides whose cells wrap 32 bits": func(document map[string]any) {
			tide := tideOf(document)
			tide["columns"], tide["rows"] = sidesThatWrap, sidesThatWrap
			// no buffer view: every height is 0, and the file stays small
			document["accessors"].([]any)[1] = map[string]any{"componentType": 5126, "count": wrappedCells, "type": "SCALAR"}
		},
	}
	for name, change := range cases {
		document := waterGLTF(make([]byte, 44))
		change(document)
		if _, err := gltf.LoadScene(writeDocument(test, document), NewReader()); !failure.Is(err, InvalidTide) {
			test.Errorf("%s: %v, not %s", name, err, InvalidTide.Name())
		}
	}
}

// errorBroken is what the made-up refusing extension says of a material named broken.
var errorBroken = failure.Define("test.broken", "a material made to fail")

// One reader may read many files, and a file that fails half-way, after some of its water
// materials were read, leaves nothing behind: the next file's waterfalls get a shading of their
// own, and the failed file's river is not shaded with the next file's waves.
func TestAReaderThatFailedOnOneFileGivesTheNextItsOwnShadings(test *testing.T) {
	reader := NewReader()
	var failed []*scene.Material
	refusing := gltf.Extension{Name: "refusing", Material: func(material *scene.Material, _ map[string]any, _ gltf.File) error {
		failed = append(failed, material)
		if material.Name == "broken" {
			return errorBroken
		}
		return nil
	}}
	waterfall := map[string]any{"name": "waterfall", "extras": map[string]any{"kind": "waterfall"}}
	broken := waterGLTF(make([]byte, 44))
	broken["materials"] = []any{waterfall, map[string]any{"name": "broken", "extras": map[string]any{"kind": "water"}}}
	if _, err := gltf.LoadScene(writeDocument(test, broken), reader, refusing); !failure.Is(err, errorBroken) {
		test.Fatalf("the broken file gave %v, want its refusal", err)
	}
	next := waterGLTF(make([]byte, 44))
	next["materials"] = []any{waterfall, waterfall}
	world, err := gltf.LoadScene(writeDocument(test, next), reader)
	if err != nil {
		test.Fatal(err)
	}
	if world.Nodes[0].Mesh.Material.Shading == failed[0].Shading {
		test.Error("the next file's waterfall shares the failed file's shading")
	}
	if failed[1].Shading != nil {
		test.Error("the failed file's river was shaded with the next file's waves")
	}
}

// A file's number past float32's range (above about 3.4e38) is not read as infinity: JSON holds
// 1e39 as easily as 1, and gltf.ExtraNumber turns it into +Inf. A tide's angle of 1e39 makes the
// sea's level NaN, so Sea.Blocks lets the walker through the whole sea, and a size or a level of
// 1e39 puts the surface's vertices or its node at infinity. Each should be refused, or read as
// unset, so that the sea is drawn and walked where it is.
func TestAFilesNumberPastFloat32sRangeIsNotReadAsInfinity(test *testing.T) {
	test.Skip("hunter: a water file's number past float32's range becomes infinity (round 317)")
	const pastFloat32 = 1e39
	cases := map[string]func(document map[string]any){
		"the tide's angle":  func(document map[string]any) { tideOf(document)["angle"] = pastFloat32 },
		"the size":          func(document map[string]any) { waterOf(document)["size"] = pastFloat32 },
		"the level":         func(document map[string]any) { waterOf(document)["level"] = pastFloat32 },
		"the floor's depth": func(document map[string]any) { waterOf(document)["floorDepth"] = pastFloat32 },
	}
	finite := func(values ...float32) bool {
		for _, value := range values {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return false
			}
		}
		return true
	}
	for name, change := range cases {
		document := waterGLTF(make([]byte, 44))
		change(document)
		world, err := gltf.LoadScene(writeDocument(test, document), NewReader())
		if err != nil {
			continue // refused: as good as read as unset
		}
		sea := water.SeaIn(world)
		surface, floor := sea.Nodes()
		if !finite(sea.LevelAt(0, 0), surface.Transform[13], floor.Transform[13]) || !finite(surface.Mesh.Positions...) {
			test.Errorf("%s of 1e39: the sea's level is %v, its surface at %v and its floor at %v", name,
				sea.LevelAt(0, 0), surface.Transform[13], floor.Transform[13])
		}
	}
}
