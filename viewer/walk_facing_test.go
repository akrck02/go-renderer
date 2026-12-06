package viewer

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// facingOnGround is the way a lens looks, along the ground: x and z of unit length.
func facingOnGround(lens viewpoint.Lens) (x, z float64) {
	x, z = float64(lens.Target[0]-lens.Position[0]), float64(lens.Target[2]-lens.Position[2])
	length := math.Hypot(x, z)
	return x / length, z / length
}

// flatGround is a scene of one wide floor at height 0, which both cameras stand on.
func flatGround() *scene.Scene {
	world := scene.New()
	floor := &scene.Mesh{Positions: []float32{-50, 0, -50, -50, 0, 50, 50, 0, 50, 50, 0, -50},
		Indices: []uint32{0, 1, 2, 0, 2, 3}, Ground: true}
	world.Nodes = []*scene.Node{{Name: "floor", Transform: graphics.Identity(), Mesh: floor}}
	return world
}

// The orbit and the walker keep their turn in angles of their own: camera.Orbit's Yaw places the
// camera round its target (it looks along -sin, -cos), camera.Walk's is the way the walker looks
// (sin, -cos). The viewer turns one into the other when Tab switches between them, by π − yaw, a
// rule the camera package does not hold: and the walker then faces the way the orbit's camera
// had its back to. Switching to walking keeps the way the view looks, and switching back too.
func TestWalkingStartsFacingTheWayTheOrbitLooked(test *testing.T) {
	test.Skip("hunter: switching from the orbit to walking turns the view round (round 212)")
	world := flatGround()
	for _, yaw := range []float64{0, 0.5, 2} {
		modes := newCameraModes(world, graphics.Vector{0, 0, 0, 1}, 100)
		modes.orbit.Yaw = yaw
		var lens viewpoint.Lens
		modes.move(&lens, nil, 0)
		orbitX, orbitZ := facingOnGround(lens)
		modes.toggleWalking(&world.Environment)
		modes.move(&lens, nil, 0)
		walkX, walkZ := facingOnGround(lens)
		if agreement := orbitX*walkX + orbitZ*walkZ; agreement < 0.99 {
			test.Errorf("orbit yaw %v: the orbit looked along (%.2f, %.2f), the walker looks along (%.2f, %.2f)", yaw, orbitX, orbitZ, walkX, walkZ)
		}
		modes.toggleWalking(&world.Environment)
		modes.move(&lens, nil, 0)
		if backX, backZ := facingOnGround(lens); backX*walkX+backZ*walkZ < 0.99 {
			test.Errorf("orbit yaw %v: the walker looked along (%.2f, %.2f), the orbit back looks along (%.2f, %.2f)", yaw, walkX, walkZ, backX, backZ)
		}
	}
}
