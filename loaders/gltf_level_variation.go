package loaders

import (
	"fmt"
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// applyLevelVariation reads a varying water surface (tides, for example) from the water extras:
//
//	"variation": {"minimum": [x, z], "maximum": [x, z], "columns": c, "rows": r,
//	              "inPhase": accessor, "inQuadrature": accessor, "angle": radians}
//
// The accessors hold rows×columns heights (row by row from the minimum z); the offset at a point
// is inPhase·cos(angle) + inQuadrature·sin(angle).
func (file *gltfFile) applyLevelVariation(environment *scene.Environment, extras map[string]any) error {
	water, _ := extras["water"].(map[string]any)
	definition, found := water["variation"].(map[string]any)
	if !found || environment.Water == nil {
		return nil
	}
	minimum := extraVector(definition, "minimum", graphics.Vector{})
	maximum := extraVector(definition, "maximum", graphics.Vector{})
	columns, columnsCounted := extraCount(definition, "columns")
	rows, rowsCounted := extraCount(definition, "rows")
	if !columnsCounted || !rowsCounted {
		return wrap(InvalidGLTF, fmt.Sprintf("water variation: %v×%v cells, want whole numbers from 1 to %d", definition["columns"], definition["rows"], largestGridSide), nil)
	}
	variation := &scene.LevelVariation{
		MinimumX: minimum[0], MinimumZ: minimum[1], MaximumX: maximum[0], MaximumZ: maximum[1],
		Columns: columns, Rows: rows, Angle: extraNumber(definition, "angle", 0),
	}
	var err error
	if variation.InPhase, err = file.readGrid(definition, "inPhase", variation); err != nil {
		return err
	}
	if variation.InQuadrature, err = file.readGrid(definition, "inQuadrature", variation); err != nil {
		return err
	}
	environment.Water.Variation = variation
	return nil
}

// readGrid reads the accessor named by a key and checks it has one value per cell.
func (file *gltfFile) readGrid(definition map[string]any, key string, variation *scene.LevelVariation) ([]float32, error) {
	accessor, isNumber := definition[key].(float64)
	if !isNumber {
		return nil, wrap(InvalidGLTF, "water variation: "+key+" needs an accessor", nil)
	}
	accessorNumber, err := partNumber("accessor", accessor, len(file.content.document.Accessors))
	if err != nil {
		return nil, wrap(InvalidGLTF, "water variation "+key, err)
	}
	values, _, err := file.content.ownedAccessor(accessorNumber)
	if err != nil {
		return nil, wrap(InvalidGLTF, "water variation "+key, err)
	}
	if int64(len(values)) != int64(variation.Columns)*int64(variation.Rows) { // in 64 bits: two sides past 65,536 wrap a 32-bit int
		return nil, wrap(InvalidGLTF, fmt.Sprintf("water variation %s: %d values for %d×%d cells", key, len(values), variation.Columns, variation.Rows), nil)
	}
	return values, nil
}

// largestGridSide is the most columns or rows a water variation's grid may have: what a 32-bit
// int holds, so a side is the same number on every machine.
const largestGridSide = math.MaxInt32

// extraCount reads a count from the extras: a whole number from 1 to largestGridSide, and false
// for anything else. Read as it was, through float32 to int, a side past an int's range became
// whatever the processor makes of it (the smallest int on x86, the largest on ARM), and a side
// past 2^24 lost its last digits.
func extraCount(extras map[string]any, key string) (int, bool) {
	number, isNumber := extras[key].(float64)
	if !isNumber || number != math.Trunc(number) || number < 1 || number > largestGridSide {
		return 0, false
	}
	return int(number), true
}
