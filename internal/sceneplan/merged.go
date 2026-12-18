package sceneplan

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// MergedBatch keeps a batch's packed instances, and the batch as meshes, for GPUs that cannot
// draw instances (OpenGL ES 2): a draw call per copy is far too slow (a forest is thousands of
// calls). The meshes are made again only when the batch changes. The 3DS does not ask for
// batches: it merges each node's whole forest itself, with MergeInstances.
type MergedBatch struct {
	packed []float32
	merged []*scene.Mesh // the copies, largestMergedVertices at most in each; stale when the batch changed
	stale  bool
	// mesh and count are what merged was made from, and textured whether its material was:
	// copies merged untextured have no UVs, so a texture given later merges them again
	mesh     *scene.Mesh
	count    int
	textured bool
}

// largestMergedVertices is the most vertices a merged mesh holds: as many as 16-bit indices can
// number below 65,535, which every OpenGL ES 2 GPU reads, so a merged batch never needs splitting.
// A single copy larger than that is still one mesh, which the backend fits as it fits any other.
const largestMergedVertices = math.MaxUint16

// MergedFor returns the batch's first count instances of mesh as meshes of whole copies, each of
// largestMergedVertices vertices at most, making them when needed. The mesh's Dirty mark is taken
// already: InstanceBatches takes every level's.
func (batch *MergedBatch) MergedFor(mesh *scene.Mesh, count int) []*scene.Mesh {
	textured := IsTextured(mesh.Material)
	if len(batch.merged) > 0 && !batch.stale && batch.mesh == mesh && batch.count == count && batch.textured == textured {
		return batch.merged
	}
	copiesPerMesh := max(largestMergedVertices/max(mesh.VertexCount(), 1), 1)
	batch.keepMeshes((count+copiesPerMesh-1)/copiesPerMesh, mesh.Name+" (instances)")
	for index, merged := range batch.merged {
		first := index * copiesPerMesh
		MergeInstances(merged, mesh, batch.packed[first*FloatsPerInstance:], min(copiesPerMesh, count-first))
		merged.Dirty = true // upload it again, into the same buffers
	}
	batch.stale, batch.mesh, batch.count, batch.textured = false, mesh, count, textured
	return batch.merged
}

// keepMeshes makes batch.merged that many meshes long, reusing the ones it had: their buffers on
// the GPU go with them. Past the slice's length its capacity holds the meshes a larger batch
// made, or nothing where append left room it never filled.
func (batch *MergedBatch) keepMeshes(meshes int, name string) {
	if meshes > cap(batch.merged) {
		batch.merged = append(batch.merged[:cap(batch.merged)], make([]*scene.Mesh, meshes-cap(batch.merged))...)
	}
	batch.merged = batch.merged[:meshes]
	for index, merged := range batch.merged {
		if merged == nil {
			batch.merged[index] = &scene.Mesh{Name: name}
		}
	}
}

// forgetMesh lets go of the mesh the batch was merged from, keeping its buffers for the next one:
// a batch kept spare after a sweep must not keep the swept group's mesh alive. No mesh is merged
// for nil, so the next MergedFor makes the copies again.
func (batch *MergedBatch) forgetMesh() {
	batch.mesh = nil
}

// MergeInstances fills into with count copies of mesh, each placed by its instance's matrix,
// its normals turned with it and its colours tinted by the instance's colour. A triangle with an
// index past the mesh's vertices is left out. A mirrored copy (a negative scale) has its triangles
// wound the other way, so its front stays its front: the merged mesh is drawn with the node's
// matrix, which does not know the copy was mirrored.
func MergeInstances(into, mesh *scene.Mesh, packed []float32, count int) {
	if len(mesh.Normals) != len(mesh.Positions) {
		mesh.ComputeNormals()
	}
	vertices := mesh.VertexCount()
	into.Positions, into.Normals = into.Positions[:0], into.Normals[:0]
	into.Colors, into.Indices, into.UVs = into.Colors[:0], into.Indices[:0], into.UVs[:0]
	uvs := UVsToDraw(mesh, mesh.Material)
	indices := mesh.Indices
	if len(indices) == 0 && anyMirrored(packed, count) {
		indices = listOrder(vertices) // a mirrored copy's triangles are wound round by their indices
	}
	for instance := range count {
		into.UVs = append(into.UVs, uvs...)
		values := packed[instance*FloatsPerInstance:]
		placement, tint := graphics.Matrix(values[0:16]), graphics.Vector(values[16:20])
		turn := NormalMatrix(placement)
		for vertex := range vertices {
			into.Positions = appendPoint(into.Positions, placement.Apply(mesh.Vertex(uint32(vertex))))
			into.Normals = appendNormal(into.Normals, turn, mesh.Normals[3*vertex:3*vertex+3])
			into.Colors = appendTinted(into.Colors, mesh.Colors, vertex, tint)
		}
		into.Indices = appendNamedTriangles(into.Indices, indices, uint32(instance*vertices), vertices, isMirrored(placement))
	}
}

// appendNamedTriangles appends a copy's triangles, its indices moved past the copies before it
// (first), leaving out a triangle with an index past the mesh's vertices: moved, it would name a
// vertex of the next copy, or one past them all. A mirrored copy's triangles are wound the other
// way round.
func appendNamedTriangles(into, indices []uint32, first uint32, vertices int, mirrored bool) []uint32 {
	for triangle := 0; triangle+2 < len(indices); triangle += 3 {
		corners := indices[triangle : triangle+3]
		if uint64(max(corners[0], corners[1], corners[2])) >= uint64(vertices) {
			continue
		}
		if mirrored {
			into = append(into, first+corners[0], first+corners[2], first+corners[1])
			continue
		}
		into = append(into, first+corners[0], first+corners[1], first+corners[2])
	}
	return into
}

// anyMirrored tells whether one of count packed instances is mirrored.
func anyMirrored(packed []float32, count int) bool {
	for instance := range count {
		if isMirrored(graphics.Matrix(packed[instance*FloatsPerInstance : instance*FloatsPerInstance+16])) {
			return true
		}
	}
	return false
}

// listOrder is the indices of an unindexed mesh's vertices, in their order: 0, 1, 2…
func listOrder(vertices int) []uint32 {
	indices := make([]uint32, vertices)
	for index := range indices {
		indices[index] = uint32(index)
	}
	return indices
}

func appendPoint(values []float32, point graphics.Vector) []float32 {
	return append(values, point[0], point[1], point[2])
}

// appendNormal turns a normal by a normal matrix (column by column) and keeps it of unit length.
func appendNormal(values []float32, turn [9]float32, normal []float32) []float32 {
	x := turn[0]*normal[0] + turn[3]*normal[1] + turn[6]*normal[2]
	y := turn[1]*normal[0] + turn[4]*normal[1] + turn[7]*normal[2]
	z := turn[2]*normal[0] + turn[5]*normal[1] + turn[8]*normal[2]
	length := float32(math.Sqrt(float64(x*x + y*y + z*z)))
	if length == 0 {
		return append(values, 0, 1, 0)
	}
	return append(values, x/length, y/length, z/length)
}

// appendTinted is a vertex's colour (white when the mesh has none) times the instance's tint.
func appendTinted(values, colors []float32, vertex int, tint graphics.Vector) []float32 {
	color := [4]float32{1, 1, 1, 1}
	if len(colors) >= 4*(vertex+1) {
		color = [4]float32(colors[4*vertex : 4*vertex+4])
	}
	return append(values, color[0]*tint[0], color[1]*tint[1], color[2]*tint[2], color[3]*tint[3])
}

// MergingStore keeps the planner's instance batches as MergedBatch.
type MergingStore struct{}

// FillBatch keeps a batch's packed instances in a MergedBatch, reusing the one it had.
func (MergingStore) FillBatch(handle any, mesh *scene.Mesh, packed []float32) any {
	batch, _ := handle.(*MergedBatch)
	if batch == nil {
		batch = &MergedBatch{}
	}
	batch.packed = append(batch.packed[:0], packed...)
	batch.stale = true
	return batch
}

// ForgetBatch lets go of a MergedBatch's instances and meshes, so the collector takes them and the
// backend frees their buffers.
func (MergingStore) ForgetBatch(handle any) {
	if batch, _ := handle.(*MergedBatch); batch != nil {
		*batch = MergedBatch{}
	}
}

// RewriteInstances replaces some packed instances of a MergedBatch in place.
func (MergingStore) RewriteInstances(handle any, position int, packed []float32) {
	batch, _ := handle.(*MergedBatch)
	if batch == nil {
		return
	}
	copy(batch.packed[position*FloatsPerInstance:], packed)
	batch.stale = true
}
