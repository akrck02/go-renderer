//go:build nintendo3ds

package nintendo3ds

import (
	"unsafe"

	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
)

// meshesOnGPU keeps the meshes a SceneRenderer draws in linear memory, baked or with their
// normals, and each node's instances merged into one mesh. Each is made the first time it is
// drawn and again when it changes, and let go of when forgetAfter frames pass without drawing it.
type meshesOnGPU struct {
	baked   map[*scene.Mesh]*bakedMesh
	shaded  map[*scene.Mesh]*shadedMesh
	forests map[forestKey]*mergedForest
	retired retiredMemory[*meshOnGPU] // copies baked again or dropped in the middle of a frame
	frames  int                       // frames drawn, to let go of meshes no longer drawn (forgetAfter)
	bakes   int                       // meshes baked since the renderer was made (SceneRenderer.Bakes)
	// vertexScratch and indexScratch are reused by every bake and upload: their contents only
	// matter until they are copied to linear memory.
	vertexScratch   []float32
	texturedScratch []float32 // vertexScratch with UVs, for textured bakes
	indexScratch    []uint16
}

func newMeshesOnGPU() meshesOnGPU {
	return meshesOnGPU{baked: map[*scene.Mesh]*bakedMesh{}, shaded: map[*scene.Mesh]*shadedMesh{},
		forests: map[forestKey]*mergedForest{}, retired: retiredMemory[*meshOnGPU]{free: (*meshOnGPU).free}}
}

// wholeForest is all of a node's instances merged into one mesh, made again only when the
// instances or their mesh change. sceneplan's batches hold only the visible cells, at their level of detail, so
// they change as the camera turns, and merging and baking a forest of 30 000 vertices again took
// a quarter of a second on a New 3DS XL. The whole node at its finest level is a few thousand
// triangles more for the GPU, which has room for them.
func (meshes *meshesOnGPU) wholeForest(node *scene.Node) *scene.Mesh {
	key := forestKey{instances: node.Instances, mesh: node.Mesh}
	forest := meshes.forests[key]
	if forest == nil {
		forest = takeReplacedForest(meshes.forests, node.Instances, meshes.frames)
	}
	source := forestSourceOf(node)
	if forest != nil && forest.source == source {
		forest.lastDrawn = meshes.frames
		return forest.merged
	}
	if forest == nil {
		forest = &mergedForest{merged: &scene.Mesh{}}
	}
	forest.merged.Name = node.Mesh.Name + " (all instances)"
	forest.source, forest.lastDrawn = source, meshes.frames
	meshes.forests[key] = forest
	sceneplan.MergeInstances(forest.merged, node.Mesh, sceneplan.PackInstances(node.Instances), len(node.Instances.Transforms))
	forest.merged.Dirty = true // bake and upload it again
	return forest.merged
}

// forgetAfter is how many frames a mesh, or a texture (textureStore), stays on the GPU at least
// without being drawn; the sweep runs every forgetAfter frames, so it is let go within twice
// that: a program that makes its scene again (a plan whose machines change colour) leaves
// its old meshes and pictures behind, and their memory, in the Go heap and in linear memory, would
// never come back.
const forgetAfter = 60

// nextFrame counts a frame, frees the copies earlier frames retired, and every forgetAfter frames
// lets go of the meshes not drawn since.
func (meshes *meshesOnGPU) nextFrame() {
	meshes.retired.freeBefore(frameNumber)
	meshes.frames++
	if meshes.frames%forgetAfter != 0 {
		return
	}
	stale := meshes.frames - forgetAfter
	for mesh, baked := range meshes.baked {
		if baked.lastDrawn < stale {
			for _, variant := range baked.variants {
				variant.onGPU.free()
			}
			delete(meshes.baked, mesh)
		}
	}
	for mesh, shaded := range meshes.shaded {
		if shaded.lastDrawn < stale {
			shaded.onGPU.free()
			delete(meshes.shaded, mesh)
		}
	}
	for key, forest := range meshes.forests {
		if forest.lastDrawn < stale {
			delete(meshes.forests, key) // its merged mesh's bakes, in meshes.baked, go when stale as above
		}
	}
}

// releaseAll lets go of every mesh on the GPU, baked, shaded or retired, and of the merged forests.
func (meshes *meshesOnGPU) releaseAll() {
	letGoOfAll(meshes.baked, func(baked *bakedMesh) {
		for _, variant := range baked.variants {
			variant.onGPU.free()
		}
	})
	letGoOfAll(meshes.shaded, func(shaded *shadedMesh) { shaded.onGPU.free() })
	clear(meshes.forests)
	meshes.retired.freeAll()
}

// bakedMesh is a mesh's baked versions on the GPU: usually one, more when the mesh is drawn by
// nodes turned differently or with different materials.
type bakedMesh struct {
	variants  []bakedVariant
	version   uint64    // the mesh's version the variants were baked at
	lastDrawn int       // the frame it was last drawn in
	uvs       []float32 // the UVs its textured bakes take (sceneplan.UVsToDraw), worked out once
}

// bakedFor returns the mesh baked for key, baking it when it is new, Dirty, or lit differently.
func (meshes *meshesOnGPU) bakedFor(mesh *scene.Mesh, key bakeKey, material *scene.Material) *meshOnGPU {
	baked := meshes.baked[mesh]
	if baked == nil {
		baked = &bakedMesh{version: mesh.Version()}
		meshes.baked[mesh] = baked
	}
	baked.lastDrawn = meshes.frames
	meshes.forgetChanged(mesh)
	if key.textured && baked.uvs == nil {
		baked.uvs = sceneplan.UVsToDraw(mesh, material)
	}
	for index := range baked.variants {
		variant := &baked.variants[index]
		if !variant.key.sameDraw(key) {
			continue // a mesh drawn in two places under lamps is lit differently in each
		}
		if !variant.key.light.closeTo(key.light) || !variant.key.lamps.closeTo(key.lamps) {
			meshes.retired.retire(variant.onGPU, frameNumber)
			variant.onGPU = meshes.uploadBaked(mesh, key, baked.uvs)
			variant.key = key
		}
		variant.lastUsed = meshes.frames
		return variant.onGPU
	}
	onGPU := meshes.uploadBaked(mesh, key, baked.uvs)
	fresh := bakedVariant{key: key, onGPU: onGPU, lastUsed: meshes.frames}
	place := placeFor(baked.variants, key.lamps.count > 0)
	if place < 0 {
		baked.variants = append(baked.variants, fresh)
		return onGPU
	}
	meshes.retired.retire(baked.variants[place].onGPU, frameNumber)
	baked.variants[place] = fresh
	return onGPU
}

// uploadBaked bakes a mesh's light and copies it to linear memory, through its own
// buffers: a mesh baked again (its colours changed) makes no new garbage.
func (meshes *meshesOnGPU) uploadBaked(mesh *scene.Mesh, key bakeKey, uvs []float32) *meshOnGPU {
	meshes.bakes++
	meshes.vertexScratch = bakeVertices(meshes.vertexScratch, mesh, key)
	if !key.textured {
		return uploadPieces(meshes.vertexScratch, mesh.Indices, floatsPerBakedVertex, &meshes.indexScratch)
	}
	meshes.texturedScratch = withUVs(meshes.texturedScratch, meshes.vertexScratch, uvs)
	return uploadPieces(meshes.texturedScratch, mesh.Indices, floatsPerTexturedBakedVertex, &meshes.indexScratch)
}

// shadedMesh is a mesh with its normals on the GPU, for the full shader.
type shadedMesh struct {
	onGPU     *meshOnGPU
	version   uint64 // the mesh's version it was copied at
	lastDrawn int
}

// uploadShaded copies a mesh, with its normals, to linear memory for the full shader the first
// time it is drawn, and again when it is Dirty.
func (meshes *meshesOnGPU) uploadShaded(mesh *scene.Mesh) *meshOnGPU {
	meshes.forgetChanged(mesh)
	shaded := meshes.shaded[mesh]
	if shaded != nil {
		shaded.lastDrawn = meshes.frames
		return shaded.onGPU
	}
	shaded = &shadedMesh{onGPU: uploadPieces(sceneplan.InterleaveVertices(mesh), mesh.Indices, sceneplan.FloatsPerVertex, &meshes.indexScratch), lastDrawn: meshes.frames, version: mesh.Version()}
	meshes.shaded[mesh] = shaded
	return shaded.onGPU
}

// forgetChanged lets go of every copy of a mesh that changed, baked and shaded: marked Dirty, or
// at another version, when another renderer took the mark first. Forgetting one copy alone left
// the other drawn as it was: a mesh shared by a still node (baked) and a moving one or water (shaded).
func (meshes *meshesOnGPU) forgetChanged(mesh *scene.Mesh) {
	mesh.ClearDirty()
	version := mesh.Version()
	if baked := meshes.baked[mesh]; baked != nil && baked.version != version {
		for _, variant := range baked.variants {
			meshes.retired.retire(variant.onGPU, frameNumber)
		}
		baked.variants, baked.uvs, baked.version = baked.variants[:0], nil, version
	}
	if shaded := meshes.shaded[mesh]; shaded != nil && shaded.version != version {
		meshes.retired.retire(shaded.onGPU, frameNumber)
		delete(meshes.shaded, mesh)
	}
}

// uploadPieces copies interleaved vertices and their triangles to linear memory, cut into pieces
// of 16-bit indices.
func uploadPieces(vertices []float32, indices []uint32, floatsPerVertex int, reusedIndices *[]uint16) *meshOnGPU {
	onGPU := &meshOnGPU{}
	if len(vertices) == 0 {
		return onGPU
	}
	for _, piece := range splitForShortIndices(vertices, indices, floatsPerVertex, reusedIndices) {
		pieceVertices := copyToLinearMemory(unsafe.Pointer(&piece.vertices[0]), len(piece.vertices)*4)
		pieceIndices := copyToLinearMemory(unsafe.Pointer(&piece.indices[0]), len(piece.indices)*2)
		if pieceVertices == nil || pieceIndices == nil {
			freeLinearMemory(pieceVertices)
			freeLinearMemory(pieceIndices)
			break // out of linear memory: draw what fits
		}
		onGPU.pieces = append(onGPU.pieces, pieceOnGPU{vertices: pieceVertices, indices: pieceIndices, count: len(piece.indices)})
	}
	return onGPU
}

// free lets go of the linear memory of every piece.
func (onGPU *meshOnGPU) free() {
	for _, piece := range onGPU.pieces {
		freeLinearMemory(piece.vertices)
		freeLinearMemory(piece.indices)
	}
	onGPU.pieces = nil
}
