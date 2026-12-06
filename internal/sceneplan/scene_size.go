package sceneplan

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// sceneMeasure keeps the scene's bounds, as scene.Scene.Bounds measures them, from frame to frame:
// each node's share of them, with what it was measured from (fittedCaster), so a frame measures
// again only the nodes that changed or moved, and a scene that grows is measured as it grows.
// Measuring the whole sample island costs about 0.6 ms, too much for every frame.
type sceneMeasure struct {
	nodes            []fittedCaster // each node's share, in the order of the frame's commands
	minimum, maximum graphics.Vector
	measured         bool // false until a first frame was measured
}

// refresh measures again the commands' nodes that changed, leaving out the planner's own (the
// water's), and tells whether the bounds may have changed.
func (measure *sceneMeasure) refresh(commands []Command, isOwn func(*scene.Node) bool) bool {
	changed, count := !measure.measured, 0
	for _, command := range commands {
		if isOwn(command.Node) {
			continue
		}
		if count < len(measure.nodes) && measure.nodes[count].node == command.Node && measure.nodes[count].holds(command) {
			count++
			continue
		}
		fitted := fittedFor(command)
		fitted.bounds = nodeBounds(command)
		if count < len(measure.nodes) {
			measure.nodes[count] = fitted
		} else {
			measure.nodes = append(measure.nodes, fitted)
		}
		count, changed = count+1, true
	}
	if count != len(measure.nodes) {
		clear(measure.nodes[count:])
		measure.nodes, changed = measure.nodes[:count], true
	}
	if changed {
		measure.unite()
	}
	return changed
}

// unite makes the scene's bounds of its nodes' shares.
func (measure *sceneMeasure) unite() {
	bounds := emptyBox()
	for _, node := range measure.nodes {
		bounds.merge(node.bounds)
	}
	measure.minimum, measure.maximum, measure.measured = bounds.minimum, bounds.maximum, true
}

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
