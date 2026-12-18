package window

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/immediate"
)

// Unbuilt is a backend not built yet: its window (Backend) and its immediate-mode renderer
// (immediate.Renderer) in one value, every method returning the backend's NotImplemented code,
// and SetMatrices doing nothing. The software, Vulkan and WebGPU backends are Unbuilt, and so is
// Metal's immediate-mode window, so a program can name them before they draw:
//
//	var Window = window.Unbuilt{NotImplemented: NotImplemented}
type Unbuilt struct {
	NotImplemented error // the backend's code, which errors.Is finds
}

// Run returns NotImplemented.
func (backend Unbuilt) Run(app *Application) error { return backend.NotImplemented }

// Draw returns NotImplemented.
func (backend Unbuilt) Draw(app *Application) error { return backend.NotImplemented }

// RenderPolygon returns NotImplemented.
func (backend Unbuilt) RenderPolygon(space graphics.CoordinateSpace, coordinates []graphics.Vector, shader *string, fill bool) error {
	return backend.NotImplemented
}

// RenderTriangle returns NotImplemented.
func (backend Unbuilt) RenderTriangle(space graphics.CoordinateSpace, coordinates []graphics.Vector, shader *string, fill bool) error {
	return backend.NotImplemented
}

// RenderRectangle returns NotImplemented.
func (backend Unbuilt) RenderRectangle(space graphics.CoordinateSpace, centre graphics.Vector, width float32, height float32, shader *string, fill bool) error {
	return backend.NotImplemented
}

// RenderImage returns NotImplemented.
func (backend Unbuilt) RenderImage(space graphics.CoordinateSpace, bytes []byte, centre graphics.Vector, width float32, height float32, shader *string) error {
	return backend.NotImplemented
}

// RenderObject returns NotImplemented.
func (backend Unbuilt) RenderObject(space graphics.CoordinateSpace, vertices []graphics.Vector, shader *string) error {
	return backend.NotImplemented
}

// RenderModel returns NotImplemented.
func (backend Unbuilt) RenderModel(space graphics.CoordinateSpace, model *immediate.Model, shader *string) error {
	return backend.NotImplemented
}

// SetMatrices does nothing yet: it has no error to return.
func (Unbuilt) SetMatrices(projection, view, model graphics.Matrix) {}
