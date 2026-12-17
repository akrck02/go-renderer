package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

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
