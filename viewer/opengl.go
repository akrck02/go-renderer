package viewer

import (
	"github.com/akrck02/go-renderer/backend/opengl"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
	"github.com/akrck02/go-renderer/window"
)

// runOpenGL shows the session through OpenGL.
func runOpenGL(session *viewer, app *window.Application) error {
	session.makeRenderer = func() (sceneDrawer, error) {
		renderer, err := opengl.NewSceneRenderer(session.fonts)
		if err != nil {
			return nil, err
		}
		return openGLScene{renderer}, nil
	}
	return (&opengl.Window{}).Run(app)
}

type openGLScene struct{ renderer *opengl.SceneRenderer }

func (scene openGLScene) draw(world *scene.Scene, camera viewpoint.Lens, width, height int, seconds float64, settings drawSettings) sceneplan.FrameStatistics {
	renderer := scene.renderer
	renderer.Shadows.Enabled, renderer.OverlayScale, renderer.Profiling = settings.shadows, settings.overlayScale, settings.profiling
	renderer.Draw(world, camera, width, height, seconds)
	return renderer.Statistics
}

func (scene openGLScene) shadingError(shading *scene.Shading) error {
	return scene.renderer.ShadingError(shading)
}
