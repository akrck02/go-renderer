package water

import (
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
