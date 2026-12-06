package viewer

import (
	"testing"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// squareGround is a flat square of walkable ground, side units wide, at a height.
func squareGround(side, height float32) *scene.Mesh {
	half := side / 2
	return &scene.Mesh{
		Positions: []float32{-half, height, -half, half, height, -half, half, height, half, -half, height, half},
		Normals:   []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0},
		Indices:   []uint32{0, 2, 1, 0, 3, 2},
	}
}

// An editing program shapes its ground as it goes: a plain it raises into a plateau, a level it
// builds up from nothing. The pointer must find the ground where it is now, as GroundHeight
// does, not only between the heights the scene had when the viewer opened it.
func TestThePointerFindsGroundRaisedAfterTheViewerOpened(test *testing.T) {
	test.Skip("hunter: View.PointOnGround searches only between the heights newViewer measured when the session opened (session.lowest, highest), so ground an editor raises later, or builds into a scene that opened empty, is never found under the pointer (severity 2, pre-existing)")
	const plateau = 20
	ground := squareGround(100, 0)
	world := scene.New()
	world.Nodes = []*scene.Node{{Name: "plain", Transform: graphics.Identity(), Mesh: ground, Ground: true}}
	session := newViewer(world)
	raised := squareGround(100, plateau)
	ground.Positions = raised.Positions
	ground.Dirty = true // the program raised it, as the docs ask
	if height, found := world.GroundHeight(0, 0); !found || height != plateau {
		test.Fatalf("the scene says the ground at the middle is %v (%v), want the plateau's %v", height, found, plateau)
	}
	view := View{Width: 800, Height: 600, world: world, lowest: session.lowest, highest: session.highest,
		Camera: camera.Lens{Position: graphics.Vector{0, 100, 1, 1}, Target: graphics.Vector{0, 0, 0, 1},
			Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 1000}}
	point, hit := view.PointOnGround(400, 300)
	if !hit || abs32(point[1]-plateau) > 0.01 {
		test.Errorf("the pointer over the plateau found %v (hit %v), want a point at height %v", point, hit, plateau)
	}
}
