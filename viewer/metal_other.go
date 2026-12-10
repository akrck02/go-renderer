//go:build !darwin

package viewer

import (
	"errors"

	"github.com/akrck02/go-renderer/backend/metal"
	"github.com/akrck02/go-renderer/window"
)

// runMetal fails everywhere but macOS, and the session falls back to OpenGL.
func runMetal(session *viewer, app *window.Application) error {
	return (&metal.SceneWindow{Fonts: session.fonts}).Run(app)
}

// metalUnavailable reports whether Metal could not start here, so the session falls back to OpenGL.
func metalUnavailable(err error) bool { return errors.Is(err, metal.Unavailable) }
