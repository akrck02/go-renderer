package sceneplan

import (
	"strconv"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 127: InterleaveHarmonics against water grids a program builds itself, which no
// loader checked (b76, 9b7ccf9, checks the loader's and OffsetAt's).

// A grid whose sides wrap a 32-bit int when multiplied: 65,537 × 65,537 cells are 131,073 there.
const sideThatWraps = 1<<16 + 1

// The floats InterleaveHarmonics gives are uploaded as a texture of Columns × Rows texels of two
// channels, which the GPU reads whole: fewer floats than that and the driver reads past them. On
// 32 bits the cells wrap, and a 65,537-wide grid gets 262,146 floats for its 8.6 billion.
func TestHarmonicsAreNeverFewerThanTheTextureTheyFill(test *testing.T) {
	test.Skip("hunter: InterleaveHarmonics multiplies the sides in int, so on 32 bits a 65537×65537 grid a program builds gets 262146 floats for a texture of 4.3 billion texels, and the upload reads past them (severity 1, pre-existing)")
	if strconv.IntSize != 32 {
		test.Skip("the cells wrap only where int has 32 bits (GOARCH=386)")
	}
	variation := &scene.LevelVariation{MinimumX: 0, MinimumZ: 0, MaximumX: 10, MaximumZ: 10,
		Columns: sideThatWraps, Rows: sideThatWraps, InPhase: []float32{1}, InQuadrature: []float32{1}}
	data := InterleaveHarmonics(variation)
	if texels := int64(variation.Columns) * int64(variation.Rows); data != nil && int64(len(data)) < 2*texels {
		test.Fatalf("%d floats for a texture of %d texels of two channels", len(data), texels)
	}
}

// A grid with a negative side, which OffsetAt reads as no grid (flat water), does not stop the
// frame either: packing it for the GPU must not panic.
func TestHarmonicsOfAGridWithANegativeSideDoNotPanic(test *testing.T) {
	test.Skip("hunter: InterleaveHarmonics makes a slice of 2·Columns·Rows floats, so a grid with a negative side, which OffsetAt reads as flat water, panics in makeslice (severity 1, pre-existing)")
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("InterleaveHarmonics panicked: %v", recovered)
		}
	}()
	variation := &scene.LevelVariation{MaximumX: 10, MaximumZ: 10, Columns: -1, Rows: 4,
		InPhase: []float32{1, 2, 3, 4}, InQuadrature: []float32{1, 2, 3, 4}}
	if offset := variation.OffsetAt(5, 5); offset != 0 {
		test.Fatalf("OffsetAt read %v from a grid with a negative side", offset)
	}
	InterleaveHarmonics(variation)
}
