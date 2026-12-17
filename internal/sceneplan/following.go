package sceneplan

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// followedNode is a node that follows the camera, met in the walk, and where the walk placed it.
type followedNode struct {
	node      *scene.Node
	transform graphics.Matrix
}

// addFollowers adds the commands of the nodes that follow the camera, after the walk's: each is
// drawn after the others of its kind, opaque or transparent (its distance below every other's
// puts it last of the transparent ones, farthest first), and takes no point light.
func (planner *Planner) addFollowers(camera viewpoint.Lens) {
	for _, followed := range planner.followers {
		material := materialOrDefault(followed.node.Mesh.Material)
		planner.commands = append(planner.commands, Command{
			Node: followed.node, World: underCamera(followed.transform, camera), Material: material,
			Transparent: IsTransparent(material), SquaredCameraDistance: -1, textureOrder: textureOrder(material),
		})
	}
}

// underCamera is a transform moved in x and z to where the camera stands, its height, turn and
// scale kept.
func underCamera(transform graphics.Matrix, camera viewpoint.Lens) graphics.Matrix {
	transform[12], transform[14] = camera.Position[0], camera.Position[2] // the translation's x and z
	return transform
}

// followsCamera tells whether a command draws a node kept under the camera
// (scene.Node.DrawnUnderCamera); a command made without a node (a backend's own) does not.
func followsCamera(command Command) bool {
	return command.Node != nil && command.Node.DrawnUnderCamera()
}
