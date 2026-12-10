package scene

import "github.com/akrck02/go-renderer/graphics"

// DetailLevel is a simpler version of a mesh. It replaces the finer versions when the model looks
// smaller on screen than ScreenSize, a fraction of the screen height (0.05 = a twentieth of it).
// It is drawn in its Mesh's own material, or in the finer version's when it has none. An
// instanced node's cells each choose their version, and each version blends over what is behind
// it as its own material says (a far card see-through, the near tree solid); opengl and gles shade
// each version in its own material, metal each in the first material of its kind, and the 3DS all
// in the finer version's.
type DetailLevel struct {
	Mesh       *Mesh
	ScreenSize float32
}

// LevelCount returns how many versions the mesh has, itself included.
func (mesh *Mesh) LevelCount() int { return 1 + len(mesh.Details) }

// Level returns a version of the mesh: 0 is the mesh itself, 1 the first detail level, and so on.
func (mesh *Mesh) Level(index int) *Mesh {
	if index <= 0 || len(mesh.Details) == 0 {
		return mesh
	}
	return mesh.Details[min(index, len(mesh.Details))-1].Mesh
}

// LevelForScreenSize returns the index of the version to draw for a model of this apparent size:
// the coarsest level whose ScreenSize is still larger than it.
func (mesh *Mesh) LevelForScreenSize(screenSize float32) int {
	level := 0
	for index, detail := range mesh.Details {
		if screenSize < detail.ScreenSize {
			level = index + 1
		}
	}
	return level
}

// Bounds returns the box around the mesh positions in its own coordinates.
func (mesh *Mesh) Bounds() (minimum, maximum graphics.Vector) {
	box := newBoundingBox()
	for index := uint32(0); int(index) < mesh.VertexCount(); index++ {
		box.include(mesh.Vertex(index))
	}
	return box.minimum, box.maximum
}
