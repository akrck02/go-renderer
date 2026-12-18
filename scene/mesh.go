package scene

import "github.com/akrck02/go-renderer/graphics"

// MaterialKind selects the shading model.
type MaterialKind int

const (
	LitKind   MaterialKind = iota // diffuse sun + sky ambient + fog
	UnlitKind                     // flat color (+ fog)
	GlowKind                      // lit by day; shines with its own colour in the dark (glowing flowers, lamps)
)

// Material describes how a mesh is shaded. Not every renderer draws every field: the
// architecture guide's table "What each renderer draws of a material" says which honours which
// (the desktop's OpenGL honours them all; the others leave out some of DoubleSided, wind sway,
// depth bias and the foliage tint).
type Material struct {
	Name        string
	Kind        MaterialKind
	BaseColor   graphics.Vector // linear RGBA multiplied with vertex colors
	DoubleSided bool
	Transparent bool
	// AlphaCutoff cuts the surface where its opacity (BaseColor × the vertex colour × the texture)
	// is under it: nothing is drawn there, and the rest is opaque, sorted and casting shadows as an
	// opaque surface does. Leaves, fences and grass cards are cut so (glTF's alphaMode MASK).
	// 0 cuts nothing.
	AlphaCutoff float32
	// Additive adds the surface's light to what is behind it instead of covering it: beams, sparks,
	// glows. It never darkens, and is drawn with the transparent surfaces (its alpha scales it).
	Additive  bool
	Sway      float32 // how much the wind bends the mesh (0 = rigid); for plants modelled with height 1
	DepthBias float32 // pulls the surface towards the camera by this share of its distance, so thin surfaces
	// lying on terrain (rivers, roads) stay visible over the terrain's simpler far versions; 0 = none
	Foliage bool // takes the environment's FoliageTint (leaves that change with the seasons)
	// Texture lays a picture over the surface (nil = none): its colour is BaseColor × the vertex
	// colour × the texture at (UV × TextureScale + TextureOffset), lit as before.
	Texture       *Texture
	TextureScale  [2]float32 // repeats of the texture for each unit of UV, along u and v; 0 = 1
	TextureOffset [2]float32 // moves the texture along u and v, in repeats
	// Shading is the material's own shading on the GPU (nil = the core's, by Kind): see Shading.
	Shading *Shading
}

// Mesh is triangle geometry. Positions and normals are xyz triples, colors rgba quads (linear),
// UVs (where on a texture each vertex lies) uv pairs. Indices are optional: without them every
// three vertices form a triangle.
type Mesh struct {
	Name      string
	Positions []float32
	Normals   []float32
	Colors    []float32
	UVs       []float32 // optional; without them a texture is projected from the positions (SurfaceUVs)
	Indices   []uint32
	Material  *Material
	Details   []DetailLevel // simpler versions for when the mesh looks small, from finer to coarser
	Ground    bool          // walkable wherever it is shown (GroundHeight); a node alone can be too (Node.Ground)
	Dirty     bool          // geometry changed: backends upload it again (TakeChanges)
	GPU       any           // backend handles; a copy made by value is given its own
	version   uint64        // the Dirty marks taken so far (TakeChanges)
}

// VertexCount returns the number of vertices.
func (mesh *Mesh) VertexCount() int { return len(mesh.Positions) / 3 }

// Vertex returns the position of a vertex. The index must be below VertexCount: past it Vertex
// panics, as indexing a slice does. Its callers walk the mesh's own indices in hot loops, which a
// check and a found flag on each vertex would slow for a mistake the loader already refuses.
func (mesh *Mesh) Vertex(index uint32) graphics.Vector {
	return graphics.Vector{mesh.Positions[3*index], mesh.Positions[3*index+1], mesh.Positions[3*index+2], 1}
}

// ForEachTriangle calls visit with the vertex indices of every triangle.
func (mesh *Mesh) ForEachTriangle(visit func(first, second, third uint32)) {
	if len(mesh.Indices) > 0 {
		for index := 0; index+2 < len(mesh.Indices); index += 3 {
			visit(mesh.Indices[index], mesh.Indices[index+1], mesh.Indices[index+2])
		}
		return
	}
	for index := uint32(0); int(index)+2 < mesh.VertexCount(); index += 3 {
		visit(index, index+1, index+2)
	}
}

// ComputeNormals fills smooth vertex normals from the triangles (weighted by triangle area). A
// triangle with an index past the positions is left out.
func (mesh *Mesh) ComputeNormals() {
	normals := make([]float32, len(mesh.Positions))
	mesh.ForEachTriangle(func(first, second, third uint32) {
		if !mesh.namesVertices(first, second, third) {
			return // an index past the positions (a mesh a program built) has no corner to turn
		}
		faceNormal := triangleNormal(mesh.Vertex(first), mesh.Vertex(second), mesh.Vertex(third))
		for _, vertex := range []uint32{first, second, third} {
			normals[3*vertex] += faceNormal[0]
			normals[3*vertex+1] += faceNormal[1]
			normals[3*vertex+2] += faceNormal[2]
		}
	})
	normalizeEachTriple(normals)
	mesh.Normals = normals
}

// namesVertices tells whether every corner of a triangle is one of the mesh's vertices: a mesh a
// program builds can hold an index past its positions, and reading that corner panicked.
func (mesh *Mesh) namesVertices(first, second, third uint32) bool {
	return uint64(max(first, second, third)) < uint64(mesh.VertexCount())
}

// triangleNormal returns the unnormalized normal of a triangle (its length is twice the area).
func triangleNormal(first, second, third graphics.Vector) graphics.Vector {
	edgeOne := graphics.Vector{second[0] - first[0], second[1] - first[1], second[2] - first[2], 0}
	edgeTwo := graphics.Vector{third[0] - first[0], third[1] - first[1], third[2] - first[2], 0}
	return edgeOne.Cross(edgeTwo)
}

// normalizeEachTriple normalizes consecutive xyz triples; zero vectors become straight up.
func normalizeEachTriple(values []float32) {
	for index := 0; index+2 < len(values); index += 3 {
		unit := graphics.Vector{values[index], values[index+1], values[index+2], 0}.Normalize()
		if unit == (graphics.Vector{}) {
			unit = graphics.Vector{0, 1, 0, 0}
		}
		values[index], values[index+1], values[index+2] = unit[0], unit[1], unit[2]
	}
}
