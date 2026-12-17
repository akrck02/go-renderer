package water

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// The surface's cells are smallest under the camera, at its centre, where the tide meets the
// coast, and grow towards its edges.
func TestTheSurfacesCellsAreSmallestAtItsCentre(test *testing.T) {
	mesh := newSurfaceGrid(100, 8, &scene.Material{})
	// the first row runs along x: vertices 0 to 8, the centre at 4
	centre := mesh.Positions[3*5] - mesh.Positions[3*4]
	edge := mesh.Positions[3*8] - mesh.Positions[3*7]
	if !(centre < edge) || mesh.Positions[0] != -50 || mesh.Positions[3*8] != 50 {
		test.Errorf("a cell at the centre is %v wide and one at the edge %v; the row runs from %v to %v",
			centre, edge, mesh.Positions[0], mesh.Positions[3*8])
	}
}

// The sea's surface and its floor are flat squares Size wide around their node, facing up: every
// vertex at height 0 within half the size, every normal straight up, and every triangle wound
// to face up, naming vertices the mesh has. A triangle wound the other way, or a cell joined to
// the wrong row, would leave holes or a surface seen only from below.
func TestTheSurfaceAndTheFloorAreFlatSquaresFacingUp(test *testing.T) {
	const size = 100
	for name, mesh := range map[string]*scene.Mesh{"surface": newSurfaceGrid(size, 4, nil), "floor": newFloorPlane(size, nil)} {
		vertices := mesh.VertexCount()
		for vertex := range vertices {
			x, y, z := mesh.Positions[3*vertex], mesh.Positions[3*vertex+1], mesh.Positions[3*vertex+2]
			if y != 0 || math.Abs(float64(x)) > size/2 || math.Abs(float64(z)) > size/2 {
				test.Errorf("%s: vertex %d lies at (%v, %v, %v), off the flat square", name, vertex, x, y, z)
			}
			if normal := mesh.Normals[3*vertex : 3*vertex+3]; normal[0] != 0 || normal[1] != 1 || normal[2] != 0 {
				test.Errorf("%s: vertex %d faces %v, not up", name, vertex, normal)
			}
		}
		area := float32(0)
		mesh.ForEachTriangle(func(first, second, third uint32) {
			if int(max(first, second, third)) >= vertices {
				test.Errorf("%s: a triangle names a vertex past its %d", name, vertices)
				return
			}
			// the y of the cross product of two sides: positive for a triangle facing up, as
			// the renderer winds them (counter-clockwise seen from above)
			at := func(index uint32) (float32, float32) { return mesh.Positions[3*index], mesh.Positions[3*index+2] }
			x0, z0 := at(first)
			x1, z1 := at(second)
			x2, z2 := at(third)
			up := (z1-z0)*(x2-x0) - (x1-x0)*(z2-z0)
			if up <= 0 {
				test.Errorf("%s: the triangle %d %d %d does not face up", name, first, second, third)
			}
			area += up / 2
		})
		if math.Abs(float64(area-size*size)) > 1e-2 {
			test.Errorf("%s: its triangles cover %v, want the whole square of %v", name, area, size*size)
		}
	}
}
