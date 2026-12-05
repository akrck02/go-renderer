//go:build nintendo3ds

package nintendo3ds

import (
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
)

// meshesOnGPU keeps the meshes a SceneRenderer draws in linear memory, baked or with their
// normals, and each node's instances merged into one mesh. Each is made the first time it is
// drawn and again when it changes, and let go of when forgetAfter frames pass without drawing it.
type meshesOnGPU struct {
	baked   map[*scene.Mesh]*bakedMesh
	shaded  map[*scene.Mesh]*shadedMesh
	forests map[*scene.Instances]*mergedForest
	frames  int // frames drawn, to let go of meshes no longer drawn (forgetAfter)
	bakes   int // meshes baked since the renderer was made (SceneRenderer.Bakes)
	// vertexScratch and indexScratch are reused by every bake and upload: their contents only
	// matter until they are copied to linear memory.
	vertexScratch   []float32
	texturedScratch []float32 // vertexScratch with UVs, for textured bakes
	indexScratch    []uint16
}

func newMeshesOnGPU() meshesOnGPU {
	return meshesOnGPU{baked: map[*scene.Mesh]*bakedMesh{}, shaded: map[*scene.Mesh]*shadedMesh{},
		forests: map[*scene.Instances]*mergedForest{}}
}

// wholeForest is all of a node's instances merged into one mesh, made again only when the
// instances change. sceneplan's batches hold only the visible cells, at their level of detail, so
// they change as the camera turns, and merging and baking a forest of 30 000 vertices again took
// a quarter of a second on a New 3DS XL. The whole node at its finest level is a few thousand
// triangles more for the GPU, which has room for them.
func (meshes *meshesOnGPU) wholeForest(node *scene.Node) *scene.Mesh {
	instances := node.Instances
	forest := meshes.forests[instances]
	if forest != nil {
		forest.lastDrawn = meshes.frames
	}
	version := instances.TakeChanges()
	if forest != nil && forest.source == node.Mesh && forest.version == version {
		return forest.merged
	}
	if forest == nil {
		forest = &mergedForest{merged: &scene.Mesh{Name: node.Mesh.Name + " (all instances)"}, lastDrawn: meshes.frames}
		meshes.forests[instances] = forest
	}
	forest.source, forest.version = node.Mesh, version
	sceneplan.MergeInstances(forest.merged, node.Mesh, sceneplan.PackInstances(instances), len(instances.Transforms))
	forest.merged.Dirty = true // bake and upload it again
	return forest.merged
}

// mergedForest is a node's instances as one mesh.
type mergedForest struct {
	source    *scene.Mesh // the instanced mesh it was made from
	version   uint64      // the instances' version it was merged at (TakeChanges)
	merged    *scene.Mesh
	lastDrawn int
}

// forgetAfter is how many frames a mesh, or a texture (textureStore), stays on the GPU without
// being drawn: a program that makes its scene again (a plan whose machines change colour) leaves
// its old meshes and pictures behind, and their memory, in the Go heap and in linear memory, would
// never come back.
const forgetAfter = 60

// nextFrame counts a frame, and every forgetAfter frames lets go of the meshes not drawn since.
func (meshes *meshesOnGPU) nextFrame() {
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
	for instances, forest := range meshes.forests {
		if forest.lastDrawn < stale {
			delete(meshes.forests, instances) // its merged mesh goes with bakedMeshes
		}
	}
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
			variant.onGPU.free()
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
	baked.variants[place].onGPU.free()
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
			variant.onGPU.free()
		}
		baked.variants, baked.uvs, baked.version = baked.variants[:0], nil, version
	}
	if shaded := meshes.shaded[mesh]; shaded != nil && shaded.version != version {
		shaded.onGPU.free()
		delete(meshes.shaded, mesh)
	}
}
