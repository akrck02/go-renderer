package loaders

import (
	"errors"
	"slices"
	"testing"
)

// A water variation with a negative number of columns and of rows, whose product matches its
// values, is refused as invalid: read as it is, the grid's next column is -3, and the first
// OffsetAt reads before the grid's start and panics.
func TestAWaterVariationWithNegativeSidesIsRefused(test *testing.T) {
	document, _ := maskedTriangle()
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	heights := littleEndianFloats(1, 2, 3, 4, 5, 6)
	data := slices.Concat(positions, heights)
	document["accessors"] = []any{
		map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
		map[string]any{"bufferView": 1, "componentType": 5126, "count": 6, "type": "SCALAR"},
	}
	document["bufferViews"] = []any{
		map[string]any{"buffer": 0, "byteLength": len(positions)},
		map[string]any{"buffer": 0, "byteOffset": len(positions), "byteLength": len(heights)},
	}
	document["buffers"] = []any{map[string]any{"byteLength": len(data)}}
	variation := map[string]any{"minimum": []float32{0, 0}, "maximum": []float32{10, 10}, "columns": -2, "rows": -3, "inPhase": 1, "inQuadrature": 1}
	document["scenes"] = []any{map[string]any{"nodes": []int{0}, "extras": map[string]any{"environment": map[string]any{"water": map[string]any{"level": 0, "variation": variation}}}}}
	loaded, err := LoadScene(writeGLB(test, document, data))
	if err != nil {
		return // refused: what the file says cannot be drawn
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Errorf("the loaded water's OffsetAt panicked: %v", recovered)
		}
	}()
	loaded.Environment.Water.Variation.OffsetAt(5, 5)
}

// waterVariationFile is a triangle with water whose variation declares the given columns and
// rows, over an accessor of four heights.
func waterVariationFile(test *testing.T, columns, rows any) string {
	test.Helper()
	document, positions := waterVariationDocument(columns, rows)
	return writeGLB(test, document, positions)
}

// waterVariationDocument is waterVariationFile's document, with its binary chunk.
func waterVariationDocument(columns, rows any) (map[string]any, []byte) {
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
	return document, positions
}

// A water variation's heights are an accessor named by a number in the extras, where JSON allows
// 1.5 as well as 1: one that is not whole names no accessor, and is refused rather than cut to
// accessor 1, as a number in glTF's own fields is.
func TestAWaterVariationWhoseAccessorNumberIsNotWholeIsInvalid(test *testing.T) {
	document, positions := waterVariationDocument(2, 2)
	water := document["scenes"].([]any)[0].(map[string]any)["extras"].(map[string]any)["environment"].(map[string]any)["water"]
	water.(map[string]any)["variation"].(map[string]any)["inPhase"] = 1.5
	if _, err := LoadScene(writeGLB(test, document, positions)); !errors.Is(err, InvalidGLTF) {
		test.Errorf("inPhase 1.5: %v, not %s", err, InvalidGLTF.Name())
	}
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

// sidesThatWrap are a water grid's columns and rows whose product, 4,295,098,369 cells, wraps
// around a 32-bit int to wrappedCells: a file that declares them with an accessor of
// wrappedCells values matches the loader's check where int has 32 bits.
const (
	sidesThatWrap = 1<<16 + 1
	wrappedCells  = 1<<17 + 1
)

// A water variation whose columns times rows overflow a 32-bit int is refused, or its surface
// reads as flat: read as it is, the grid holds 131,073 heights for 4 billion cells, and OffsetAt
// at the water's middle reads millions of heights past its end and panics.
func TestAWaterGridWhoseCellsOverflow32BitsIsRefused(test *testing.T) {
	document, _ := maskedTriangle()
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	document["accessors"] = []any{
		map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
		// no buffer view: every height is 0, and the file stays small
		map[string]any{"componentType": 5126, "count": wrappedCells, "type": "SCALAR"},
	}
	document["bufferViews"] = []any{map[string]any{"buffer": 0, "byteLength": len(positions)}}
	document["buffers"] = []any{map[string]any{"byteLength": len(positions)}}
	variation := map[string]any{"minimum": []float32{0, 0}, "maximum": []float32{10, 10},
		"columns": sidesThatWrap, "rows": sidesThatWrap, "inPhase": 1, "inQuadrature": 1}
	document["scenes"] = []any{map[string]any{"nodes": []int{0}, "extras": map[string]any{"environment": map[string]any{"water": map[string]any{"level": 0, "variation": variation}}}}}
	loaded, err := LoadScene(writeGLB(test, document, positions))
	if err != nil {
		return // refused: what the file says cannot be drawn
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Errorf("the loaded water's OffsetAt panicked: %v", recovered)
		}
	}()
	loaded.Environment.Water.Variation.OffsetAt(5, 5)
}
