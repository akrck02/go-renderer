package nintendo3ds

import "github.com/akrck02/go-renderer/scene"

// forestSource is what a node's instances merged into one mesh (wholeForest) were made from: the
// instanced mesh and its version, and the instances' version. A forest whose source is the same
// is drawn as it was merged; one whose trees moved or whose tree mesh was edited is merged again.
type forestSource struct {
	mesh                          *scene.Mesh
	meshVersion, instancesVersion uint64
}

// forestSourceOf is what a node's merged instances are made from now. It takes the mesh's Dirty
// mark into its version, as a backend does once it has the mesh's new shape: the forest is the
// only copy of the mesh this renderer draws, and other renderers still see the version change.
func forestSourceOf(node *scene.Node) forestSource {
	node.Mesh.ClearDirty()
	return forestSource{mesh: node.Mesh, meshVersion: node.Mesh.Version(), instancesVersion: node.Instances.TakeChanges()}
}
