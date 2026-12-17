package viewer

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// framesBetweenShadingChecks is how often the session looks for shadings that failed to build: a
// renderer builds a shading the first frame it draws it, and a program may add one at any time.
// Looking now and then, not every frame, keeps a frame free of the walk.
const framesBetweenShadingChecks = 60

// shadingReports remembers which shadings' errors the session already told, so each is told
// once, and counts the frames to the next check.
type shadingReports struct {
	told          map[*scene.Shading]struct{}
	framesToCheck int
	visit         func(node *scene.Node, world graphics.Matrix) // checkNode, made once: a method value made every check would allocate
}

// reportShadingErrors tells, as a notice, each shading of the scene its renderer could not build
// (and draws with the core's shading instead), once per shading, every framesBetweenShadingChecks
// frames.
func (session *viewer) reportShadingErrors() {
	reports := &session.shadingReports
	if reports.framesToCheck > 0 {
		reports.framesToCheck--
		return
	}
	reports.framesToCheck = framesBetweenShadingChecks - 1
	if reports.visit == nil {
		reports.told, reports.visit = map[*scene.Shading]struct{}{}, session.checkNode
	}
	session.world.Walk(reports.visit)
}

// checkNode tells a node's shading's error, unless it was told already.
func (session *viewer) checkNode(node *scene.Node, _ graphics.Matrix) {
	if node.Mesh == nil || node.Mesh.Material == nil || node.Mesh.Material.Shading == nil {
		return
	}
	shading := node.Mesh.Material.Shading
	if _, told := session.shadingReports.told[shading]; told {
		return
	}
	err := session.renderer.shadingError(shading)
	if err == nil {
		return
	}
	session.shadingReports.told[shading] = struct{}{}
	session.world.Overlay.AddNotice(fallbackIcon, "Shading "+shading.Name+" drawn plain: "+err.Error(), graphics.Vector{})
}
