package loaders

import (
	"errors"
	"testing"
)

// waterVariationFile is a triangle with water whose variation declares the given columns and
// rows, over an accessor of four heights.
func waterVariationFile(test *testing.T, columns, rows any) string {
	test.Helper()
	document, _ := maskedTriangle()
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	document["accessors"] = []any{
		map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
		map[string]any{"componentType": 5126, "count": 4, "type": "SCALAR"}, // no view: four zeros
	}
	document["bufferViews"] = []any{map[string]any{"buffer": 0, "byteLength": len(positions)}}
	document["buffers"] = []any{map[string]any{"byteLength": len(positions)}}
	variation := map[string]any{"minimum": []float32{0, 0}, "maximum": []float32{10, 10},
		"columns": columns, "rows": rows, "inPhase": 1, "inQuadrature": 1}
	document["scenes"] = []any{map[string]any{"nodes": []int{0}, "extras": map[string]any{"environment": map[string]any{"water": map[string]any{"level": 0, "variation": variation}}}}}
	return writeGLB(test, document, positions)
}

// A water grid's sides are whole numbers of cells from 1 to what a 32-bit int holds: anything
// else is refused with its code, where a fraction was cut, and a side past an int's range became
// whatever the processor made of it (the smallest int on x86, the largest on ARM).
func TestAWaterGridsSidesAreWholeCountsAnIntHolds(test *testing.T) {
	cases := []struct {
		name          string
		columns, rows any
	}{
		{"a fraction, cut to the heights it has", 2.5, 2.9},
		{"none", 0, 4},
		{"below zero", -2, -2},
		{"past a 32-bit int", 4294967300.0, 1},
		{"not a number", "two", 2},
	}
	for _, each := range cases {
		if _, err := LoadScene(waterVariationFile(test, each.columns, each.rows)); !errors.Is(err, InvalidGLTF) {
			test.Errorf("%s (%v×%v): %v, not %s", each.name, each.columns, each.rows, err, InvalidGLTF.Name())
		}
	}
	loaded, err := LoadScene(waterVariationFile(test, 2, 2))
	if err != nil || loaded.Environment.Water.Variation.Columns != 2 {
		test.Errorf("a 2×2 grid of four heights: %v", err)
	}
}
