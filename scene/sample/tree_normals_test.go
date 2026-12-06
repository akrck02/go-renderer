package sample

import "testing"

// The island's trees are cones whose triangles go clockwise seen from outside, so the normals
// ComputeNormals gives them point into the tree. The desktop, browser and Metal shaders turn a
// normal round on a face seen from behind (gl_FrontFacing), which hides it; the 3DS bakes the
// light into each vertex from its normal alone (nintendo3ds/bake.go), so there the side of a tree
// facing the sun is dark and the side away from it lit. island3ds draws this island.
func TestATreesNormalsPointOutOfIt(test *testing.T) {
	test.Skip("hunter: coneMesh winds its sides clockwise, so the trees' normals point inwards and the 3DS, which bakes light from normals, lights them inside out (severity 2, pre-existing)")
	fine := treeMesh()
	for _, mesh := range []struct {
		name      string
		positions []float32
		normals   []float32
	}{{"near", fine.Positions, fine.Normals}, {"far", fine.Details[0].Mesh.Positions, fine.Details[0].Mesh.Normals}} {
		for vertex := 0; 3*vertex+2 < len(mesh.positions); vertex++ {
			x, y, z := mesh.positions[3*vertex], mesh.positions[3*vertex+1], mesh.positions[3*vertex+2]
			if y != 0 {
				continue // the tip, where every side meets
			}
			outward := x*mesh.normals[3*vertex] + z*mesh.normals[3*vertex+2]
			if outward <= 0 {
				test.Fatalf("the %s tree's normal at (%v, %v, %v) is %v, pointing into it", mesh.name, x, y, z,
					mesh.normals[3*vertex:3*vertex+3])
			}
		}
	}
}
