package opengl

import (
	"github.com/akrck02/go-renderer/backend/gles"
	"github.com/akrck02/go-renderer/overlay"
)

// FlatRenderer draws a 2D draw list on a plain background, with no scene, sky or camera: the
// window of an application that is only an interface. It is gles' renderer, which browsers and
// phones use, drawn through OpenGL 4.1, so a whole frame is one clear and one draw call on every
// platform. Create and use it on the thread that owns the OpenGL context.
type FlatRenderer = gles.FlatRenderer

// NewFlatRenderer prepares the atlas and shaders; text is drawn in fonts (overlay.Fonts{} for the
// default ones). Call it after the OpenGL context exists.
func NewFlatRenderer(fonts overlay.Fonts) (*FlatRenderer, error) {
	return gles.NewFlatRenderer(newDesktopFunctions(), fonts)
}
