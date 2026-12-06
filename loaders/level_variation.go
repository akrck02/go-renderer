package loaders

import (
	"fmt"

	"github.com/akrck02/go-renderer/failure"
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
	variation := &scene.LevelVariation{
		MinimumX: minimum[0], MinimumZ: minimum[1], MaximumX: maximum[0], MaximumZ: maximum[1],
		Columns: int(extraNumber(definition, "columns", 0)), Rows: int(extraNumber(definition, "rows", 0)),
		Angle: extraNumber(definition, "angle", 0),
	}
	if variation.Columns <= 0 || variation.Rows <= 0 { // negative sides could still multiply to the values' count
		return failure.Wrap(InvalidGLTF, fmt.Sprintf("water variation: %d×%d cells", variation.Columns, variation.Rows), nil)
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
		return nil, failure.Wrap(InvalidGLTF, "water variation: "+key+" needs an accessor", nil)
	}
	values, _, err := file.ownedAccessor(int(accessor))
	if err != nil {
		return nil, failure.Wrap(InvalidGLTF, "water variation "+key, err)
	}
	if len(values) != variation.Columns*variation.Rows {
		return nil, failure.Wrap(InvalidGLTF, fmt.Sprintf("water variation %s: %d values for %d×%d cells", key, len(values), variation.Columns, variation.Rows), nil)
	}
	return values, nil
}
