package sceneplan

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 41: a merged batch at the 16-bit cap, and when it shrinks and grows again.

// batchOf is a batch of count copies of mesh, each placed one unit further along x.
func batchOf(count int) *MergedBatch {
	packed := make([]float32, count*FloatsPerInstance)
	for copyIndex := range count {
		placed := graphics.Translate(graphics.Vector{float32(copyIndex), 0, 0, 0})
		copy(packed[copyIndex*FloatsPerInstance:], placed[:])
		copy(packed[copyIndex*FloatsPerInstance+16:], []float32{1, 1, 1, 1})
	}
	return &MergedBatch{packed: packed}
}

// meshOfVertices is a mesh of count vertices in triangles, the last one closed on vertex 0.
func meshOfVertices(count int) *scene.Mesh {
	mesh := &scene.Mesh{}
	for vertex := range count {
		mesh.Positions = append(mesh.Positions, float32(vertex), 0, 0)
		mesh.Normals = append(mesh.Normals, 0, 1, 0)
	}
	for vertex := 0; vertex+2 < count; vertex += 3 {
		mesh.Indices = append(mesh.Indices, uint32(vertex), uint32(vertex+1), uint32(vertex+2))
	}
	if count%3 != 0 {
		mesh.Indices = append(mesh.Indices, 0, uint32(count-2), uint32(count-1))
	}
	return mesh
}

// mergedShapes is the vertices of each merged mesh, and its largest index.
func mergedShapes(meshes []*scene.Mesh) (vertices []int, largest []uint32) {
	for _, merged := range meshes {
		vertices = append(vertices, merged.VertexCount())
		largest = append(largest, slices.Max(merged.Indices))
	}
	return vertices, largest
}

// Whole copies fill each merged mesh up to 65,535 vertices, so its indices end at 65,534, below
// the strip-ending 65,535: one copy more starts a second mesh, and a copy larger than the cap is
// a mesh of its own.
func TestMergedMeshesHoldWholeCopiesUpToTheCap(test *testing.T) {
	cases := []struct {
		name     string
		vertices int
		count    int
		want     []int
	}{
		{"21,845 triangles fill one mesh", 3, 21845, []int{65535}},
		{"one triangle more starts another", 3, 21846, []int{65535, 3}},
		{"two copies of 32,768 never share", 32768, 2, []int{32768, 32768}},
		{"a copy of 65,535 is a mesh alone", 65535, 2, []int{65535, 65535}},
		{"a copy past the cap is a mesh alone", 70000, 2, []int{70000, 70000}},
		{"copies of 4,000 fill 16 a mesh", 4000, 17, []int{64000, 4000}},
	}
	for _, each := range cases {
		test.Run(each.name, func(test *testing.T) {
			mesh := meshOfVertices(each.vertices)
			vertices, largest := mergedShapes(batchOf(each.count).MergedFor(mesh, each.count))
			if !slices.Equal(vertices, each.want) {
				test.Fatalf("merged meshes of %v vertices, want %v", vertices, each.want)
			}
			for index, top := range largest {
				if int(top) != vertices[index]-1 {
					test.Errorf("merged mesh %d of %d vertices has its largest index %d", index, vertices[index], top)
				}
			}
		})
	}
}

// A batch that shrinks to fewer meshes and grows again reuses the meshes it had, with the GPU
// buffers they carry, and each holds the copies it should: the dropped copies come back.
func TestAMergedBatchThatShrinksAndGrowsKeepsItsMeshes(test *testing.T) {
	mesh := meshOfVertices(30000)
	batch := batchOf(5)
	first := slices.Clone(batch.MergedFor(mesh, 5))
	if vertices, _ := mergedShapes(first); !slices.Equal(vertices, []int{60000, 60000, 30000}) {
		test.Fatalf("five copies of 30,000 merged into %v", vertices)
	}
	for _, merged := range first {
		merged.Dirty = false
	}
	if shrunk, _ := mergedShapes(batch.MergedFor(mesh, 2)); !slices.Equal(shrunk, []int{60000}) {
		test.Fatalf("two copies merged into %v", shrunk)
	}
	again := batch.MergedFor(mesh, 5)
	for index := range again {
		if again[index] != first[index] || !again[index].Dirty {
			test.Errorf("mesh %d is new or not marked for upload after growing back", index)
		}
	}
	lastCopy := again[2].Positions[0]
	if lastCopy != 4 { // the fifth copy is placed four units along, its first vertex at x = 0
		test.Errorf("the fifth copy starts at x = %v, want 4", lastCopy)
	}
}

// A batch that grows into more meshes than it ever had makes the new ones: growing from three
// meshes to four reaches a slot that append reserved but never filled.
func TestAMergedBatchGrowingPastItsMeshesMakesNewOnes(test *testing.T) {
	mesh := meshOfVertices(30000)
	batch := batchOf(9)
	for _, count := range []int{5, 7, 9} {
		merged := batch.MergedFor(mesh, count)
		if len(merged) != (count+1)/2 || slices.Contains(merged, nil) {
			test.Fatalf("%d copies of 30,000 merged into %d meshes, some missing", count, len(merged))
		}
	}
}

// Growing, shrinking and growing past any earlier length, a batch never hands out a missing mesh,
// and a mesh it had keeps its place, with its buffers.
func TestAMergedBatchGrowingAndShrinkingInTurnKeepsEveryMesh(test *testing.T) {
	mesh := meshOfVertices(30000)
	batch := batchOf(18)
	var seen []*scene.Mesh
	for _, count := range []int{2, 6, 1, 12, 4, 18, 3} {
		merged := batch.MergedFor(mesh, count)
		if len(merged) != (count+1)/2 || slices.Contains(merged, nil) {
			test.Fatalf("%d copies merged into %d meshes, some missing", count, len(merged))
		}
		for index, each := range merged {
			if index < len(seen) && seen[index] != each {
				test.Fatalf("%d copies: mesh %d is new, though the batch had one there", count, index)
			}
		}
		if len(merged) > len(seen) {
			seen = append(seen, merged[len(seen):]...)
		}
	}
}
