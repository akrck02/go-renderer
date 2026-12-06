package viewer

import (
	"math/rand"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// groundSquare is a walkable square of ground 100 units wide, flat at a height.
func groundSquare(height float32) *scene.Mesh {
	return &scene.Mesh{Ground: true,
		Positions: []float32{-50, height, -50, 50, height, -50, 50, height, 50, -50, height, 50},
		Indices:   []uint32{0, 2, 1, 0, 3, 2}}
}

// An editing program raises and lowers its ground as the user works (a terrain editor). The
// pointer must find the ground where it is now, not only within the heights the scene had when
// the viewer opened.
func TestThePointerFindsGroundAnEditingProgramRaisedOrLowered(test *testing.T) {
	const edits = 200
	random := rand.New(rand.NewSource(1))
	ground := &scene.Node{Mesh: groundSquare(0)}
	world := scene.New()
	world.Nodes = []*scene.Node{ground}
	session := newViewer(world)
	app := newApplication(session, DefaultOptions(), "test")
	for edit := 0; edit < edits; edit++ {
		height := float32(random.Intn(41) - 20)
		ground.Mesh = groundSquare(height)
		view := session.view(app)
		view.Width, view.Height = 800, 500
		view.Camera.Position = graphics.Vector{random.Float32()*60 - 30, height + 10 + random.Float32()*40, random.Float32()*60 - 30, 1}
		view.Camera.Target = graphics.Vector{random.Float32()*40 - 20, height, random.Float32()*40 - 20, 1}
		point, onGround := view.PointOnGround(400, 250)
		if !onGround {
			test.Fatalf("ground moved to height %v: the pointer at the window's middle missed it", height)
		}
		if difference := point[1] - height; difference > 1e-3 || difference < -1e-3 {
			test.Fatalf("ground at height %v: the pointer found %v", height, point)
		}
	}
}
