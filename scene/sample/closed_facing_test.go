package sample

import "testing"

// TestEveryFaceOfTheSampleScenesPointsOut lets a face pass that points up, for the ground, but
// asks it of every mesh: a box whose bottom faced into it, upward, would pass. Here a sheet of
// ground faces up and every other one-sided face faces out of its mesh, the bottoms of boxes
// included, which the 3DS lights by their normals as it does the rest.
func TestEveryClosedMeshOfTheSampleScenesFacesOutOnEverySide(test *testing.T) {
	for _, mesh := range sampleMeshes() {
		if mesh.Material != nil && mesh.Material.DoubleSided {
			continue // drawn from both sides
		}
		middle := meshMiddle(mesh)
		triangles := mesh.VertexCount() / 3
		if len(mesh.Indices) > 0 {
			triangles = len(mesh.Indices) / 3
		}
		for triangle := range triangles {
			normal, faceMiddle := faceNormal(mesh, triangle)
			facesOut := normal.Dot(between(middle, faceMiddle)) > 0
			if mesh.Ground {
				facesOut = normal[1] > 0
			}
			if !facesOut {
				test.Errorf("%s: triangle %d faces the wrong way (normal %v)", mesh.Name, triangle, normal)
				break
			}
		}
	}
}
