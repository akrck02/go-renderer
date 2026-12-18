package viewer

import (
	"errors"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// failingShadings is a renderer that draws nothing and could not build the shadings it lists.
type failingShadings map[*scene.Shading]error

func (failing failingShadings) draw(*scene.Scene, viewpoint.Lens, int, int, float64, drawSettings) sceneplan.FrameStatistics {
	return sceneplan.FrameStatistics{}
}

func (failing failingShadings) shadingError(shading *scene.Shading) error { return failing[shading] }

// A shading the renderer could not build is drawn plain, which a person would not know why: the
// viewer says so in a notice that names it, once however many frames and meshes draw it.
func TestAShadingThatFailedIsToldOnceInANotice(test *testing.T) {
	broken := &scene.Shading{Name: "lava"}
	working := &scene.Shading{Name: "glass"}
	world := scene.New()
	for _, shading := range []*scene.Shading{broken, broken, working} {
		mesh := &scene.Mesh{Material: &scene.Material{Shading: shading}}
		world.Nodes = append(world.Nodes, &scene.Node{Transform: graphics.Identity(), Mesh: mesh})
	}
	session := newViewer(world)
	session.renderer = failingShadings{broken: errors.New("does not compile")}
	for range 3 * framesBetweenShadingChecks {
		session.reportShadingErrors()
	}
	notices := world.Overlay.Notices
	if len(notices) != 1 {
		test.Fatalf("%d notices were shown, want one for the lava", len(notices))
	}
	if text := notices[0].Text; !strings.Contains(text, "lava") || !strings.Contains(text, "does not compile") {
		test.Errorf("the notice says %q, want the shading's name and why", text)
	}
}

// A mesh's simpler versions are drawn in their own materials (sceneplan's levelMaterial), so a
// far level may be drawn with a shading of its own. When that shading fails it is drawn plain as
// much as one on the mesh itself, and a person is owed the same notice.
func TestAShadingOfADetailLevelThatFailedIsToldInANotice(test *testing.T) {
	broken := &scene.Shading{Name: "far lava"}
	far := &scene.Mesh{Material: &scene.Material{Shading: broken}}
	near := &scene.Mesh{Material: &scene.Material{}, Details: []scene.DetailLevel{{Mesh: far, ScreenSize: 0.1}}}
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: near}}
	session := newViewer(world)
	session.renderer = failingShadings{broken: errors.New("does not compile")}
	for range 2 * framesBetweenShadingChecks {
		session.reportShadingErrors()
	}
	if notices := world.Overlay.Notices; len(notices) != 1 || !strings.Contains(notices[0].Text, "far lava") {
		test.Errorf("the notices are %v, want one for the far level's lava", notices)
	}
}

// The shadings told are kept only while the scene holds them: a program that swaps its meshes
// for new ones, each with a shading that fails, must not have the session keep them all.
func TestAToldShadingTheSceneNoLongerHoldsIsLetGo(test *testing.T) {
	broken := &scene.Shading{Name: "lava"}
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: &scene.Mesh{Material: &scene.Material{Shading: broken}}}}
	session := newViewer(world)
	session.renderer = failingShadings{broken: errors.New("does not compile")}
	for range 2 * framesBetweenShadingChecks {
		session.reportShadingErrors()
	}
	if len(session.shadingReports.told) != 1 {
		test.Fatalf("%d shadings are kept as told, want the lava", len(session.shadingReports.told))
	}
	world.Nodes = nil
	for range 2 * framesBetweenShadingChecks {
		session.reportShadingErrors()
	}
	if told := len(session.shadingReports.told); told != 0 {
		test.Errorf("%d shadings the scene no longer holds are kept as told, want none", told)
	}
	if notices := len(world.Overlay.Notices); notices != 1 {
		test.Errorf("%d notices were shown, want the one for the lava", notices)
	}
}
