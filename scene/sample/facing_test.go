package sample

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// sampleMeshes are the meshes of the sample scenes, with their coarser levels.
func sampleMeshes() []*scene.Mesh {
	var meshes []*scene.Mesh
	for _, world := range []*scene.Scene{Island(), Night()} {
		world.Walk(func(node *scene.Node, _ graphics.Matrix) {
			if node.Mesh == nil {
				return
			}
			meshes = append(meshes, node.Mesh)
			for _, detail := range node.Mesh.Details {
				meshes = append(meshes, detail.Mesh)
			}
		})
	}
	return meshes
}

// faceNormal is a triangle's normal by its winding (counter-clockwise faces the viewer), with
// its middle, for the triangle'th of a mesh.
func faceNormal(mesh *scene.Mesh, triangle int) (normal, middle graphics.Vector) {
	corners := [3]graphics.Vector{}
	for which := range corners {
		index := uint32(3*triangle + which)
		if len(mesh.Indices) > 0 {
			index = mesh.Indices[index]
		}
		corners[which] = mesh.Vertex(index)
		for axis := range 3 {
			middle[axis] += corners[which][axis] / 3
		}
	}
	return between(corners[0], corners[1]).Cross(between(corners[0], corners[2])), middle
}

// between is the step from one point to another.
func between(from, to graphics.Vector) graphics.Vector {
	return graphics.Vector{to[0] - from[0], to[1] - from[1], to[2] - from[2], 0}
}

// meshMiddle is the average of a mesh's positions.
func meshMiddle(mesh *scene.Mesh) graphics.Vector {
	var middle graphics.Vector
	for vertex := range mesh.VertexCount() {
		for axis := range 3 {
			middle[axis] += mesh.Positions[3*vertex+axis] / float32(mesh.VertexCount())
		}
	}
	return middle
}

// Every one-sided face of the sample scenes faces out of its mesh, or up for a sheet of ground:
// the 3DS lights a vertex by its normal alone, which ComputeNormals takes from the winding, so a
// face wound the wrong way is lit from behind there (the trees were, until their cones turned).
func TestEveryFaceOfTheSampleScenesPointsOut(test *testing.T) {
	for _, mesh := range sampleMeshes() {
		if mesh.Material != nil && mesh.Material.DoubleSided {
			continue // drawn from both sides, as the shaders turn the normal to the viewer
		}
		middle := meshMiddle(mesh)
		triangles := mesh.VertexCount() / 3
		if len(mesh.Indices) > 0 {
			triangles = len(mesh.Indices) / 3
		}
		for triangle := range triangles {
			normal, faceMiddle := faceNormal(mesh, triangle)
			if normal.Dot(between(middle, faceMiddle)) < 0 && normal[1] <= 0 {
				test.Errorf("%s: triangle %d faces into the mesh (normal %v)", mesh.Name, triangle, normal)
				break
			}
		}
	}
}
