package gles

import (
	"math"
	"slices"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// View is one picture DrawViews draws: an eye of a headset.
type View struct {
	// Target is the framebuffer it is drawn into, with a depth buffer. Views may share one, each
	// in its own viewport.
	Target Framebuffer
	// X, Y, Width and Height are its viewport in the target, in pixels from the bottom-left.
	X, Y, Width, Height int
	// View and Projection are the eye's matrices (see viewpoint.Rig and
	// graphics.PerspectiveFromFieldOfView).
	View, Projection graphics.Matrix
	// Eye is the eye in the world: lighting, fog and a shading's reflections are worked out from it.
	Eye graphics.Vector
}

// planHeight is the height of the picture DrawViews plans for: the planner only reads the aspect
// from the size, so any height will do.
const planHeight = 1000

// DrawViews plans the frame once, from covering (see viewpoint.CoveringLens) and its aspect (width
// over height), and draws it in every view with the view's own matrices and eye. There is no
// overlay (labels, header, notices, draw list): a headset has no screen to pin it to. A view of
// zero or negative size is skipped, and with no other there is nothing to plan.
func (renderer *SceneRenderer) DrawViews(world *scene.Scene, covering viewpoint.Lens, aspect float32, views []View) {
	if !slices.ContainsFunc(views, View.hasSize) {
		return
	}
	if aspect <= 0 {
		aspect = 1
	}
	frame := renderer.plan(world, covering, int(math.Round(float64(aspect)*planHeight)), planHeight)
	for index, view := range views {
		if !view.hasSize() {
			continue
		}
		renderer.functions.BindFramebuffer(FramebufferTarget, view.Target)
		renderer.functions.SetViewport(view.X, view.Y, view.Width, view.Height)
		if !targetDrawnBefore(views[:index], view.Target) {
			renderer.clear(frame.Light) // a clear fills the whole target, so only before its first view
		}
		matrices := sceneplan.CameraMatrices{Projection: view.Projection, View: view.View,
			ViewProjection: view.Projection.Multiply(view.View)}
		renderer.setFrameUniforms(world.Environment.Effective(), frame.Light, view.Eye, matrices)
		renderer.drawFrame(frame)
	}
}

// hasSize tells whether a view covers any pixel: one of zero or negative size is not drawn.
func (view View) hasSize() bool { return view.Width > 0 && view.Height > 0 }

// targetDrawnBefore tells whether one of the views already drew in target.
func targetDrawnBefore(views []View, target Framebuffer) bool {
	for _, view := range views {
		if view.Target == target && view.hasSize() {
			return true
		}
	}
	return false
}
