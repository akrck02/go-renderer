package window

import (
	"errors"
	"testing"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/immediate"
)

// A program may pick a backend not built yet (cmd/triangle's -backend vulkan) and must be told so
// by every call, with the backend's own code, never by a frame that silently draws nothing.
func TestEveryMethodOfAnUnbuiltBackendSaysItIsNotImplemented(test *testing.T) {
	notImplemented := failure.Define("example.not-implemented", "the example backend is not built yet")
	var backend Backend = Unbuilt{NotImplemented: notImplemented}
	var renderer immediate.Renderer = Unbuilt{NotImplemented: notImplemented}
	calls := map[string]error{
		"RenderPolygon":   renderer.RenderPolygon(graphics.LocalSpace, nil, nil, false),
		"RenderTriangle":  renderer.RenderTriangle(graphics.LocalSpace, nil, nil, false),
		"RenderRectangle": renderer.RenderRectangle(graphics.LocalSpace, graphics.Vector{}, 1, 1, nil, false),
		"RenderImage":     renderer.RenderImage(graphics.LocalSpace, nil, graphics.Vector{}, 1, 1, nil),
		"RenderObject":    renderer.RenderObject(graphics.LocalSpace, nil, nil),
		"RenderModel":     renderer.RenderModel(graphics.LocalSpace, nil, nil),
		"Run":             backend.Run(nil),
		"Draw":            backend.Draw(nil),
	}
	for name, err := range calls {
		if !errors.Is(err, notImplemented) {
			test.Errorf("%s returned %v, not %s", name, err, notImplemented.Name())
		}
	}
}
