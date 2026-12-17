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
