package sceneplan

import (
	"slices"
	"strconv"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// The two grids of a water variation are packed cell by cell, in-phase then in-quadrature, as the
// two channels of a texture of Columns × Rows.
func TestHarmonicsArePackedCellByCell(test *testing.T) {
	variation := &scene.LevelVariation{Columns: 2, Rows: 1, InPhase: []float32{1, 2}, InQuadrature: []float32{3, 4}}
	if packed := InterleaveHarmonics(variation); !slices.Equal(packed, []float32{1, 3, 2, 4}) {
		test.Errorf("packed %v, want [1 3 2 4]", packed)
	}
}

// A variation whose grids cannot be read packs nothing, and the water stays flat: sides past
// 65,536 multiplied in a 32-bit int (the 3DS, the browser) wrapped below zero or to a few cells,
// and making the texture's data panicked, or 4 billion cells were asked for.
func TestHarmonicsOfAGridThatCannotBeReadAreNothing(test *testing.T) {
	const side = 1<<16 + 1
	grid := make([]float32, 1<<17+1) // as many heights as side × side leaves once wrapped in 32 bits
	cases := map[string]*scene.LevelVariation{
		"sides past an int":    {Columns: side, Rows: side, InPhase: grid, InQuadrature: grid},
		"a side below zero":    {Columns: -2, Rows: -2, InPhase: grid, InQuadrature: grid},
		"grids that are short": {Columns: 4, Rows: 4, InPhase: []float32{1}, InQuadrature: []float32{1}},
	}
	for name, variation := range cases {
		if packed := InterleaveHarmonics(variation); packed != nil {
			test.Errorf("%s: packed %d values, want none", name, len(packed))
		}
	}
}

// A grid whose sides wrap a 32-bit int when multiplied: 65,537 × 65,537 cells are 131,073 there.
const sideThatWraps = 1<<16 + 1

// The floats InterleaveHarmonics gives are uploaded as a texture of Columns × Rows texels of two
// channels, which the GPU reads whole: fewer floats than that and the driver reads past them. On
// 32 bits the cells wrap, and a 65,537-wide grid gets 262,146 floats for its 8.6 billion.
func TestHarmonicsAreNeverFewerThanTheTextureTheyFill(test *testing.T) {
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

// A mesh a program builds can hold an index past its positions: the walkable ground leaves that
// triangle out (d26c153) and Split and Gather give it a corner at the origin (33daa63). Drawn
// without normals, its normals are computed first, and that must not panic the frame either: the
// triangles whose corners exist still get theirs.
func TestAMeshWithAStrayIndexAndNoNormalsIsPacked(test *testing.T) {
	mesh := &scene.Mesh{
		Positions: []float32{0, 0, 0, 1, 0, 0, 0, 0, 1, 5, 0, 5},
		Indices:   []uint32{0, 2, 1, 1, 2, 9}, // the second triangle's last corner names no vertex
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("packing the mesh panicked: %v", recovered)
		}
	}()
	packed := InterleaveVertices(mesh)
	if len(packed) != mesh.VertexCount()*FloatsPerVertex {
		test.Fatalf("packed %d values, want %d", len(packed), mesh.VertexCount()*FloatsPerVertex)
	}
	if up := packed[4]; up != 1 { // the first vertex's normal, from the triangle whose corners exist
		test.Errorf("the first vertex's normal has y %v, want 1", up)
	}
}

// Packed instances carry each instance's matrix and colour, in order, and white for an instance
// without a colour, as the shaders tint every copy by it.
func TestPackedInstancesCarryTheirMatricesAndColoursWhiteWhenMissing(test *testing.T) {
	moved := graphics.Translate(graphics.Vector{10, 0, 0, 0})
	instances := &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity(), moved}}
	white := graphics.Vector{1, 1, 1, 1}
	red := graphics.Vector{1, 0, 0, 1}
	for name, colours := range map[string][]graphics.Vector{"no colours": nil, "a colour each": {red, red}} {
		instances.Colors = colours
		packed := PackInstances(instances)
		if len(packed) != 2*FloatsPerInstance {
			test.Fatalf("%s: %d values packed, want %d", name, len(packed), 2*FloatsPerInstance)
		}
		second := packed[FloatsPerInstance:]
		want := white
		if colours != nil {
			want = red
		}
		if graphics.Matrix(second[0:16]) != moved || graphics.Vector(second[16:20]) != want {
			test.Errorf("%s: the second instance is packed as %v, want its matrix and %v", name, second, want)
		}
	}
}
