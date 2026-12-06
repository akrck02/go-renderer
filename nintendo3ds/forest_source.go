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

// forestKey names a merged forest by its instances and its mesh: a glTF mesh of several
// primitives makes a node and a child per primitive that share one Instances, and with one forest
// per Instances the trunk's and the crown's would be merged and baked again in turn every frame.
type forestKey struct {
	instances *scene.Instances
	mesh      *scene.Mesh
}

// mergedForest is a node's instances as one mesh.
type mergedForest struct {
	source    forestSource // what it was merged from
	merged    *scene.Mesh
	lastDrawn int
}

// takeReplacedForest finds a forest of the same instances not drawn this frame, and takes it out
// of forests: its node was given another mesh. Its merged mesh is merged again from the new one,
// and its baked copy reused, as when forests were kept by instances alone, so a program that
// gives a node a new mesh every frame does not fill linear memory until the next sweep.
func takeReplacedForest(forests map[forestKey]*mergedForest, instances *scene.Instances, frame int) *mergedForest {
	for key, forest := range forests {
		if key.instances == instances && forest.lastDrawn != frame {
			delete(forests, key)
			return forest
		}
	}
	return nil
}
