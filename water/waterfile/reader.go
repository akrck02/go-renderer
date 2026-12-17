// Package waterfile reads the water package's sea, rivers and waterfalls from a glTF file's
// extras (docs/4-guides/4-gltf-extras.md), as a glTF extension. It is a package of its own so a
// program that builds its water in code does not carry the glTF loader with it.
package waterfile

import (
	"fmt"
	"math"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/gltf"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/water"
)

// NewReader is the glTF extension that reads water from a file's extras: a material whose "kind"
// is "water" is a river (water.River), one whose kind is "waterfall" a waterfall
// (water.Waterfall), and the scene's "environment"."water" is a sea (water.NewSea), added to the
// scene, where water.SeaIn finds it. A program passes it to the loader:
//
//	world, err := gltf.LoadScene(path, waterfile.NewReader())
//
// The rivers of one file share one shading, whose waves are as long as its sea's, and so do its
// waterfalls; one reader can read many files, each with shadings of its own.
func NewReader() gltf.Extension {
	reader := &fileReader{}
	return gltf.Extension{Name: "water", Material: reader.readMaterial, Scene: reader.readScene}
}

// fileReader keeps what a file's materials and its scene share: the rivers met, which take their
// shading once the sea's waves are known, and the waterfalls' shading.
type fileReader struct {
	rivers    []*scene.Material
	waterfall *scene.Shading
}

// readMaterial gives a material whose kind is water or a waterfall its shading.
func (reader *fileReader) readMaterial(material *scene.Material, extras map[string]any, _ gltf.File) error {
	switch extras["kind"] {
	case "water":
		reader.rivers = append(reader.rivers, material)
		becomeWater(material, nil) // its shading comes with the scene (readScene)
	case "waterfall":
		if reader.waterfall == nil {
			reader.waterfall = water.Waterfall()
		}
		becomeWater(material, reader.waterfall)
	}
	return nil
}

// becomeWater draws a material with a water shading: translucent, and not shaded by the core.
func becomeWater(material *scene.Material, shading *scene.Shading) {
	material.Shading, material.Transparent = shading, true
	// TODO(akrck02): the loader stops reading water kinds in proposal 7's T14; until then the
	// kind it gave is taken back, so the core does not shade this material as water too.
	material.Kind = scene.LitKind
}

// readScene adds the sea the environment's extras describe, with its tide, and gives the file's
// rivers one shading, with the sea's waves.
func (reader *fileReader) readScene(world *scene.Scene, extras map[string]any, file gltf.File) error {
	defer reader.forget()    // the next file's materials take shadings of their own
	waveLength := float32(1) // a river with no sea beside it
	environment, _ := extras["environment"].(map[string]any)
	if definition, found := environment["water"].(map[string]any); found {
		sea, err := seaFrom(definition, file)
		if err != nil {
			return err
		}
		sea.AddTo(world)
		// TODO(akrck02): the loader stops reading the core's water in proposal 7's T14; until
		// then it is let go, so the core does not draw a second sea over this one.
		world.Environment.Water = nil
		waveLength = sea.WaveLength()
	}
	reader.shadeRivers(waveLength)
	return nil
}

// shadeRivers gives every river met one shading, its waves waveLength long.
func (reader *fileReader) shadeRivers(waveLength float32) {
	if len(reader.rivers) == 0 {
		return
	}
	river := water.River(waveLength)
	for _, material := range reader.rivers {
		material.Shading = river
	}
}

// forget lets go of what the file's materials took.
func (reader *fileReader) forget() {
	reader.rivers, reader.waterfall = nil, nil
}

// seaFrom makes the sea its extras describe, with its tide.
func seaFrom(definition map[string]any, file gltf.File) (*water.Sea, error) {
	settings := seaSettingsFrom(definition)
	if variation, varies := definition["variation"].(map[string]any); varies {
		tide, err := tideFrom(variation, file)
		if err != nil {
			return nil, err
		}
		settings.Tide = tide
	}
	return water.NewSea(settings), nil
}

// The defaults files have always had, which a sea made in code need not share: a file's sea
// without a deep colour has a dark teal floor, where water.SeaSettings' zero gives a black one.
var (
	fileDeepColor    = graphics.Vector{0.05, 0.22, 0.28, 0.85}
	fileShallowColor = graphics.Vector{0.3, 0.62, 0.6, 0.5}
)

// fileSize is how wide a file's sea is when it does not say, in world units.
const fileSize = 1000

// seaSettingsFrom reads a sea from its extras, with the defaults files have always had.
func seaSettingsFrom(definition map[string]any) water.SeaSettings {
	return water.SeaSettings{
		Level:      number(definition, "level", 0),
		Deep:       vector(definition, "deep", fileDeepColor),
		Shallow:    vector(definition, "shallow", fileShallowColor),
		Size:       number(definition, "size", fileSize),
		WaveLength: number(definition, "waveLength", 0),
		FloorDepth: number(definition, "floorDepth", 0),
		ColorDepth: number(definition, "colorDepth", 0),
		ShoreFade:  number(definition, "shoreFade", 0),
	}
}

// tideFrom reads a tide from the water's "variation":
//
//	{"minimum": [x, z], "maximum": [x, z], "columns": c, "rows": r,
//	 "inPhase": accessor, "inQuadrature": accessor, "angle": radians}
//
// The accessors hold rows×columns heights, row by row from the minimum z.
func tideFrom(variation map[string]any, file gltf.File) (*water.Tide, error) {
	minimum, maximum := vector(variation, "minimum", graphics.Vector{}), vector(variation, "maximum", graphics.Vector{})
	columns, columnsCounted := count(variation, "columns")
	rows, rowsCounted := count(variation, "rows")
	if !columnsCounted || !rowsCounted {
		return nil, failure.Wrap(InvalidTide, fmt.Sprintf("%v×%v cells, want whole numbers from 1 to %d", variation["columns"], variation["rows"], largestGridSide), nil)
	}
	tide := &water.Tide{MinimumX: minimum[0], MinimumZ: minimum[1], MaximumX: maximum[0], MaximumZ: maximum[1],
		Columns: columns, Rows: rows, Angle: number(variation, "angle", 0)}
	var err error
	if tide.InPhase, err = grid(variation, "inPhase", tide, file); err != nil {
		return nil, err
	}
	if tide.InQuadrature, err = grid(variation, "inQuadrature", tide, file); err != nil {
		return nil, err
	}
	return tide, nil
}

// grid reads the accessor named by a key, and checks it holds one height per cell.
func grid(variation map[string]any, key string, tide *water.Tide, file gltf.File) ([]float32, error) {
	values, _, err := file.AccessorNamed(variation, key)
	if err != nil {
		return nil, failure.Wrap(InvalidTide, key, err)
	}
	if int64(len(values)) != int64(tide.Columns)*int64(tide.Rows) { // in 64 bits: two sides past 65,536 wrap a 32-bit int
		return nil, failure.Wrap(InvalidTide, fmt.Sprintf("%s: %d values for %d×%d cells", key, len(values), tide.Columns, tide.Rows), nil)
	}
	return values, nil
}

// largestGridSide is the most columns or rows a tide's grid may have: what a 32-bit int holds,
// so a side is the same number on every machine.
const largestGridSide = math.MaxInt32

// count reads a count from the extras: a whole number from 1 to largestGridSide, and false for
// anything else.
func count(extras map[string]any, key string) (int, bool) {
	value, isNumber := extras[key].(float64)
	if !isNumber || value != math.Trunc(value) || value < 1 || value > largestGridSide {
		return 0, false
	}
	return int(value), true
}

// number reads the number under a key, or fallback when it is missing or not a number.
func number(extras map[string]any, key string, fallback float32) float32 {
	if value, isNumber := extras[key].(float64); isNumber {
		return float32(value)
	}
	return fallback
}

// vector reads up to four numbers under a key over a fallback: those missing, or not numbers,
// keep the fallback's.
func vector(extras map[string]any, key string, fallback graphics.Vector) graphics.Vector {
	values, _ := extras[key].([]any) // none: the loop below leaves the fallback
	result := fallback
	for component := 0; component < len(values) && component < len(result); component++ {
		if value, isNumber := values[component].(float64); isNumber {
			result[component] = float32(value)
		}
	}
	return result
}
