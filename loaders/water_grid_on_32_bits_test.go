package loaders

import "testing"

// Hunter q, round 124: a water variation's grid on 32 bits (the browser's WebAssembly, the 3DS).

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
	test.Skip("hunter: columns times rows of a water variation overflow a 32-bit int, so a file of 65537×65537 cells and 131073 heights loads and OffsetAt panics; seen with GOARCH=386 (severity 3, pre-existing)")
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
