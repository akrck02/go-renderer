package gltf

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
)

// ExtraVector reads up to four numbers under key in a node's, a material's or the scene's extras
// (JSON numbers, so float64) over fallback: a missing key, or a value that is not a number or is
// past float32's range (1e39), keeps the fallback's. An Extension reads its own extras with it, as the loader does:
//
//	color := gltf.ExtraVector(extras, "color", graphics.Vector{1, 1, 1, 1})
func ExtraVector(extras map[string]any, key string, fallback graphics.Vector) graphics.Vector {
	values, _ := extras[key].([]any) // none: the loop below leaves the fallback
	result := fallback
	for component := 0; component < len(values) && component < 4; component++ {
		if number, isNumber := extraFloat32(values[component]); isNumber {
			result[component] = number
		}
	}
	return result
}

// ExtraNumber reads the number under key in extras, or fallback when it is missing, not a number
// or past float32's range, as ExtraVector reads a vector.
func ExtraNumber(extras map[string]any, key string, fallback float32) float32 {
	if number, isNumber := extraFloat32(extras[key]); isNumber {
		return number
	}
	return fallback
}

// extraFloat32 reads a JSON number as a float32, and tells whether it is one: valid JSON can be
// past float32's range, and would become infinity.
func extraFloat32(value any) (float32, bool) {
	number, isNumber := value.(float64)
	narrowed := float32(number)
	return narrowed, isNumber && !math.IsInf(float64(narrowed), 0)
}
