package sceneplan

import "github.com/akrck02/go-renderer/graphics"

// sceneMeasure keeps the scene's bounds, as scene.Scene.Bounds measures them, from frame to frame:
// each node's share of them, with what it was measured from (fittedCasters), so a frame measures
// again only the nodes that changed or moved, and a scene that grows is measured as it grows.
// Measuring the whole sample island costs about 0.6 ms, too much for every frame.
type sceneMeasure struct {
	nodes            fittedCasters
	minimum, maximum graphics.Vector
	measured         bool // false until a first frame was measured
}

// refresh measures again the walked nodes' commands that changed, and tells whether the bounds
// may have changed.
func (measure *sceneMeasure) refresh(walked []Command) bool {
	bounds, changed := measure.nodes.refit(walked, nodeMeasure{})
	if !changed && measure.measured {
		return false
	}
	if !changed { // a first frame with nothing to measure
		bounds = emptyBox()
	}
	measure.minimum, measure.maximum, measure.measured = bounds.minimum, bounds.maximum, true
	return true
}

// nodeMeasure measures a node's share of the scene's bounds (nodeBounds).
type nodeMeasure struct{}

func (nodeMeasure) measure(command Command) box { return nodeBounds(command) }

// nodeBounds is a node's share of the scene's bounds, as Scene.Bounds counts it: its instances by
// their origins, or else its mesh's vertices, where the node's world matrix puts them, leaving out
// points that are not finite.
func nodeBounds(command Command) box {
	bounds, origin := emptyBox(), graphics.Vector{0, 0, 0, 1}
	if instances := command.Node.Instances; instances != nil {
		for _, transform := range instances.Transforms {
			bounds.includeFinite(command.World.Multiply(transform).Apply(origin))
		}
		return bounds
	}
	mesh := command.Node.Mesh
	for index := uint32(0); int(index) < mesh.VertexCount(); index++ {
		bounds.includeFinite(command.World.Apply(mesh.Vertex(index)))
	}
	return bounds
}

// includeFinite grows the box to hold a point whose x, y and z are finite, as Scene.Bounds does;
// it leaves out any other.
func (bounds *box) includeFinite(point graphics.Vector) {
	if isFinite(point[0]) && isFinite(point[1]) && isFinite(point[2]) {
		bounds.include(point)
	}
}
