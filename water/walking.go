package water

import "github.com/akrck02/go-renderer/scene"

// Blocks tells where a walker on a scene's ground cannot go because of the sea: where the ground
// lies at or under the sea's surface, its tide included, and where there is no ground at all.
// It is what the viewer's Options.Blocked takes:
//
//	options.Blocked = sea.Blocks(world)
func (sea *Sea) Blocks(world *scene.Scene) func(x, z float32) bool {
	return func(x, z float32) bool {
		height, found := world.GroundHeight(x, z)
		return !found || height <= sea.LevelAt(x, z)
	}
}
