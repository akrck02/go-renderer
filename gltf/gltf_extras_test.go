package gltf

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// A colour in the extras is four numbers, its opacity last: ExtraVector reads all four, so a
// half-clear glow stays half clear, and leaves a fifth number, which no vector holds.
func TestAnExtraVectorReadsFourNumbersAndNoMore(test *testing.T) {
	extras := map[string]any{"color": []any{0.1, 0.2, 0.3, 0.5, 9.0}}
	if color := ExtraVector(extras, "color", graphics.Vector{1, 1, 1, 1}); color != (graphics.Vector{0.1, 0.2, 0.3, 0.5}) {
		test.Errorf("read %v, want {0.1 0.2 0.3 0.5}", color)
	}
}

// JSON holds 1e39 as easily as 1, but a float32 cannot: read as infinity, it would put a sun or a
// sea's level nowhere. Such a number keeps the fallback, in a vector as on its own.
func TestAnExtraPastFloat32sRangeKeepsTheFallback(test *testing.T) {
	const pastFloat32 = 1e39
	extras := map[string]any{"level": pastFloat32, "depth": -pastFloat32, "color": []any{0.5, pastFloat32}}
	for _, key := range []string{"level", "depth"} {
		if read := ExtraNumber(extras, key, 2); read != 2 {
			test.Errorf("read the %s as %v, want the fallback 2", key, read)
		}
	}
	if color := ExtraVector(extras, "color", graphics.Vector{1, 1, 1, 1}); color != (graphics.Vector{0.5, 1, 1, 1}) {
		test.Errorf("read %v, want {0.5 1 1 1}", color)
	}
}
