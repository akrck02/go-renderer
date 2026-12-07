package scene

import "testing"

func TestComputeNormalsPointAwayFromCounterClockwiseFacesAndUpWhenFlat(test *testing.T) {
	mesh := &Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0, 5, 5, 5, 5, 5, 5, 5, 5, 5}}
	mesh.ComputeNormals()
	want := []float32{0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 1, 0, 0, 1, 0, 0, 1, 0}
	for index := range want {
		if mesh.Normals[index] != want[index] {
			test.Fatalf("normals %v, want %v", mesh.Normals, want)
		}
	}
}
