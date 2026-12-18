package scene

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
)

// placedGround is a walkable node and where the index found it: its mesh and its world matrix.
// A node that has moved since the index was built is moving, and its triangles are in its own
// part, built again each time it moves, so a raft moving every frame does not build the whole
// island's index again with it.
type placedGround struct {
	node   *Node
	mesh   *Mesh
	world  graphics.Matrix
	moving bool
	part   *groundIndex
}

// InvalidateGround drops the ground index; call it after changing walkable meshes' vertices.
// Walkable nodes moved, hidden, shown, added or removed are noticed without it.
func (scene *Scene) InvalidateGround() { scene.ground = nil }

// GroundHeight returns the highest walkable surface at (x, z), before vertical scaling. The index
// it keeps follows the walkable nodes: one that moves (a raft) has its own part, built again
// where it now is, and the index is built again when one is hidden (a drawbridge raised) or
// added, or a node becomes walkable or stops being.
func (scene *Scene) GroundHeight(x, z float32) (float32, bool) {
	return scene.currentGround().height(x, z)
}

// GroundHeights returns the lowest and highest walkable surface anywhere, before vertical
// scaling, as the ground is now: a search along a ray for the ground (viewpoint.Ray.PointOnGround)
// covers only those heights, and a program that edits its ground moves them. It is false when
// the scene has no walkable surface.
func (scene *Scene) GroundHeights() (lowest, highest float32, found bool) {
	return scene.currentGround().heights()
}

// currentGround is the ground index as the walkable nodes are now, built again or followed as
// GroundHeight describes.
func (scene *Scene) currentGround() *groundIndex {
	switch {
	case scene.ground == nil || !scene.ground.follow(scene):
		scene.ground = buildGround(placedGrounds(scene))
	case scene.ground.regroup:
		scene.ground = buildGround(scene.ground.placed)
	}
	return scene.ground
}

// buildGround builds the index of the placed nodes: one for those that stay where they were
// found, and a part for each moving one.
func buildGround(placed []placedGround) *groundIndex {
	index := buildGroundIndex(collectGroundTriangles(placed, false))
	index.placed = placed
	for number := range placed {
		if placed[number].moving {
			placed[number].part = buildGroundIndex(collectGroundTriangles(placed[number:number+1], true))
			index.moving = append(index.moving, int32(number))
		}
	}
	return index
}

// height is the highest surface at (x, z) in the index and in its moving parts.
func (index *groundIndex) height(x, z float32) (float32, bool) {
	highest, found := index.heightAt(x, z)
	for _, number := range index.moving {
		if height, inside := index.placed[number].part.heightAt(x, z); inside && (!found || height > highest) {
			highest, found = height, true
		}
	}
	return highest, found
}

// heights is the lowest and highest surface in the index and in its moving parts.
func (index *groundIndex) heights() (lowest, highest float32, found bool) {
	lowest, highest = index.lowest, index.highest
	for _, number := range index.moving {
		part := index.placed[number].part
		lowest, highest = min(lowest, part.lowest), max(highest, part.highest)
	}
	return lowest, highest, lowest <= highest
}

// isGroundSource tells whether the index takes the node's triangles: walkable, and not drawn as
// instances, which are many and move.
func isGroundSource(node *Node) bool { return node.Walkable() && node.Instances == nil }

// placedGrounds lists the scene's visible walkable nodes, in the order Walk visits them.
func placedGrounds(scene *Scene) []placedGround {
	var placed []placedGround
	scene.Walk(func(node *Node, world graphics.Matrix) {
		if isGroundSource(node) {
			placed = append(placed, placedGround{node: node, mesh: node.Mesh, world: world})
		}
	})
	return placed
}

// follow tells whether the scene's visible walkable nodes are those the index was built from, in
// the same order, with the same meshes. Those that moved are noted where they now are, and a
// moving one's part is built again. It walks the scene as Walk does, without allocating unless a
// node moved or the tree is deeper than walkLevelsOnStack: GroundHeight asks it at every question.
func (index *groundIndex) follow(scene *Scene) bool {
	matched := 0
	levels := make([]walkLevel, 0, walkLevelsOnStack)
	levels = append(levels, walkLevel{nodes: scene.Nodes, parentWorld: graphics.Identity()})
	for {
		node, parentWorld, rest := nextVisibleNode(levels)
		if node == nil {
			return matched == len(index.placed)
		}
		levels = rest
		source := isGroundSource(node)
		if !source && len(node.Children) == 0 {
			continue // most nodes: nothing walkable here, and no matrix to work out
		}
		world := placedUnder(parentWorld, node)
		if source {
			if !index.followNode(matched, node, world) {
				return false
			}
			matched++
		}
		levels = descend(levels, node, world)
	}
}

// followNode checks a walkable node against the placed ground of that number, and notes it
// where it now is if it moved; false when it is not the node placed there (nodes were added,
// removed, hidden or given other meshes).
func (index *groundIndex) followNode(number int, node *Node, world graphics.Matrix) bool {
	if number >= len(index.placed) {
		return false // walkable nodes were added
	}
	ground := &index.placed[number]
	if ground.node != node || ground.mesh != node.Mesh {
		return false
	}
	if !sameMatrix(ground.world, world) && !ground.move(world) {
		index.regroup = true
	}
	return true
}

// move notes the node where it now is, and tells whether its part followed it. One already
// moving has its part built again; one moving for the first time is only marked, as its
// triangles are still in the index's own lists, which must be built again without them.
func (ground *placedGround) move(world graphics.Matrix) bool {
	ground.world = world
	ground.moving = true
	if ground.part == nil {
		return false
	}
	ground.part = buildGroundIndex(collectGroundTriangles([]placedGround{*ground}, true))
	return true
}

// sameMatrix tells whether two matrices hold the same values, bit for bit: a matrix with a NaN
// is the same as itself, where == would call it moved at every question and build again.
func sameMatrix(first, second graphics.Matrix) bool {
	for element := range first {
		if math.Float32bits(first[element]) != math.Float32bits(second[element]) {
			return false
		}
	}
	return true
}
