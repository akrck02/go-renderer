package water

import "github.com/akrck02/go-renderer/scene"

// newSurfaceGrid makes the sea's surface, size wide, as a grid whose cells are small near its
// centre (under the camera, which it follows) and large far away, so a surface the tide lifts
// meets the coast accurately nearby. A size not above zero is defaultSize; divisions not above
// zero, defaultGridDivisions.
func newSurfaceGrid(size float32, divisions int, material *scene.Material) *scene.Mesh {
	if !(size > 0) {
		size = defaultSize
	}
	if divisions <= 0 {
		divisions = defaultGridDivisions
	}
	half := size / 2
	vertices := divisions + 1
	// made at their size at once: grown by append, the slices of a grid this size were most of
	// building the scene
	mesh := &scene.Mesh{Name: "water",
		Positions: make([]float32, 0, 3*vertices*vertices), Normals: make([]float32, 0, 3*vertices*vertices),
		Indices: make([]uint32, 0, 6*divisions*divisions), Material: material}
	for row := range vertices {
		for column := range vertices {
			mesh.Positions = append(mesh.Positions, half*denseNearCentre(column, vertices), 0, half*denseNearCentre(row, vertices))
			mesh.Normals = append(mesh.Normals, 0, 1, 0)
		}
	}
	for row := range divisions {
		for column := range divisions {
			corner := uint32(row*vertices + column)
			next := corner + uint32(vertices)
			mesh.Indices = append(mesh.Indices, corner, next, corner+1, corner+1, next, next+1)
		}
	}
	return mesh
}

// denseNearCentre maps a grid index to -1..1 with a quadratic spacing: fine in the middle.
func denseNearCentre(index, count int) float32 {
	linear := 2*float32(index)/float32(count-1) - 1
	if linear < 0 {
		return -linear * linear
	}
	return linear * linear
}

// newFloorPlane makes the sea's floor: one square, size wide (defaultSize when not above zero).
func newFloorPlane(size float32, material *scene.Material) *scene.Mesh {
	if !(size > 0) {
		size = defaultSize
	}
	half := size / 2
	return &scene.Mesh{
		Name:      "water floor",
		Positions: []float32{-half, 0, -half, half, 0, -half, -half, 0, half, half, 0, half},
		Normals:   []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0},
		Indices:   []uint32{0, 2, 1, 1, 2, 3},
		Material:  material,
	}
}
