package gltf

import "github.com/akrck02/go-renderer/graphics"

// ExtraVector reads up to four numbers under key in a node's, a material's or the scene's extras
// (JSON numbers, so float64) over fallback: a missing key, or a value that is not a number, keeps
// the fallback's. An Extension reads its own extras with it, as the loader does:
//
//	color := gltf.ExtraVector(extras, "color", graphics.Vector{1, 1, 1, 1})
func ExtraVector(extras map[string]any, key string, fallback graphics.Vector) graphics.Vector {
	values, _ := extras[key].([]any) // none: the loop below leaves the fallback
	result := fallback
	for component := 0; component < len(values) && component < 4; component++ {
		if number, isNumber := values[component].(float64); isNumber {
			result[component] = float32(number)
		}
	}
	return result
}

// ExtraNumber reads the number under key in extras, or fallback when it is missing or not a
// number, as ExtraVector reads a vector.
func ExtraNumber(extras map[string]any, key string, fallback float32) float32 {
	if number, isNumber := extras[key].(float64); isNumber {
		return float32(number)
	}
	return fallback
}
