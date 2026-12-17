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
