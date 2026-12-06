package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/viewpoint"
)

// A depth bias is pulled along the way the camera looks, and the shader is told whether the
// camera sees along parallel lines (orthographic) or along lines to its eye (perspective).
func TestTheDepthBiasAxisIsTheWayTheCameraLooksAndItsProjection(test *testing.T) {
	lens := viewpoint.Lens{Position: graphics.Vector{0, 12, 0, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 0, -1, 0}}
	for orthographicHeight, wantW := range map[float32]float32{0: 0, 14: 1} {
		lens.OrthographicHeight = orthographicHeight
		matrices := ComputeCameraMatrices(lens, 100, 100)
		axis := DepthBiasAxis(matrices.View, matrices.Projection)
		if axis[0] != 0 || axis[1] != -1 || axis[2] != 0 || axis[3] != wantW {
			test.Errorf("orthographic height %v: the axis is %v, want straight down and w %v", orthographicHeight, axis, wantW)
		}
	}
}
