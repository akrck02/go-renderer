package viewer

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
	"github.com/akrck02/go-renderer/window"
)

// sceneDrawer is the scene renderer a session draws with: OpenGL's or Metal's. Each backend's
// wiring (runOpenGL in opengl.go, runMetal in metal_*.go) is the only code that imports it, so the
// session knows backends only through this interface.
type sceneDrawer interface {
	draw(world *scene.Scene, camera viewpoint.Lens, width, height int, seconds float64, settings drawSettings) sceneplan.FrameStatistics
	// shadingError is why the renderer could not build a shading, which it draws with the core's
	// shading instead, or nil when it built it or has not drawn it yet.
	shadingError(shading *scene.Shading) error
}

// drawSettings are what the session changes on its renderer before each frame.
type drawSettings struct {
	shadows      bool
	overlayScale float32
	profiling    bool
}

// show shows the session through the backend the options name: Metal falls back to OpenGL when
// it cannot start, unless Metal was asked for by name.
func (session *viewer) show(app *window.Application, backend Backend) error {
	if backend.usesMetal() {
		err := runMetal(session, app)
		if !metalUnavailable(err) || backend == Metal {
			return err
		}
		session.world.Overlay.AddNotice(fallbackIcon, "Drawing through OpenGL: "+err.Error(), graphics.Vector{})
		app.Input = input.NewState()
	}
	return runOpenGL(session, app)
}
