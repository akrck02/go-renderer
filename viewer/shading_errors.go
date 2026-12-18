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
// once while the scene holds it, and counts the frames to the next check.
type shadingReports struct {
	told          map[*scene.Shading]bool // true when the check under way met the shading in the scene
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
		reports.told, reports.visit = map[*scene.Shading]bool{}, session.checkNode
	}
	session.world.Walk(reports.visit)
	for shading, met := range reports.told { // a shading the scene no longer holds is let go
		if !met {
			delete(reports.told, shading)
			continue
		}
		reports.told[shading] = false
	}
}

// checkNode tells the errors of the shadings a node's mesh is drawn with: its own material's and
// its detail levels', each drawn in its own material when it has one (sceneplan's levelMaterial).
func (session *viewer) checkNode(node *scene.Node, _ graphics.Matrix) {
	if node.Mesh == nil {
		return
	}
	for index := range node.Mesh.LevelCount() {
		if level := node.Mesh.Level(index); level != nil && level.Material != nil && level.Material.Shading != nil {
			session.checkShading(level.Material.Shading)
		}
	}
}

// checkShading tells a shading's error, unless it was told already.
func (session *viewer) checkShading(shading *scene.Shading) {
	told := session.shadingReports.told
	if _, found := told[shading]; found {
		told[shading] = true
		return
	}
	err := session.renderer.shadingError(shading)
	if err == nil {
		return
	}
	told[shading] = true
	session.world.Overlay.AddNotice(fallbackIcon, "Shading "+shading.Name+" drawn plain: "+err.Error(), graphics.Vector{})
}
