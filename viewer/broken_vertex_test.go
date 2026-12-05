package viewer

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 51: files a stranger hands in.

// A scene with one vertex that is not a number (a broken export, a glTF buffer of NaN) is framed
// by its other vertices: math.Min and math.Max carry the NaN into the scene's bounds, the size
// and centre the cameras start from are NaN, and the visor's capture of such a .glb never ends
// under Mesa's llvmpipe, stuck in the first draw.
func TestASceneWithOneVertexThatIsNotANumberIsFramedByTheOthers(test *testing.T) {
	test.Skip("hunter: one NaN vertex makes the scene's bounds, the cameras and the visor's capture NaN; the capture hangs under llvmpipe (severity 3, pre-existing)")
	notANumber := float32(math.NaN())
	world := scene.New()
	world.Nodes = []*scene.Node{
		{Transform: graphics.Identity(), Mesh: &scene.Mesh{Positions: []float32{0, 0, 0, 20, 0, 0, 0, 0, 20}}},
		{Transform: graphics.Identity(), Mesh: &scene.Mesh{Positions: []float32{0, 0, 0, notANumber, 0, 0, 0, 0, 10}}},
	}
	session := newViewer(world)
	if math.IsNaN(float64(session.sceneSize)) || math.IsNaN(float64(session.orbit.Target[0])) || math.IsNaN(session.orbit.Distance) {
		test.Errorf("the scene is framed with size %v, around %v at %v", session.sceneSize, session.orbit.Target, session.orbit.Distance)
	}
}
