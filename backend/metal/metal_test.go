package metal

import (
	"errors"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// A program that picks Metal's immediate-mode backend is told it is not built yet, with Metal's
// code; its flat and scene windows are the ones that draw.
func TestMetalsImmediateModeBackendSaysItIsNotImplemented(test *testing.T) {
	if err := Window.Run(nil); !errors.Is(err, NotImplemented) {
		test.Errorf("Run returned %v, not %s", err, NotImplemented.Name())
	}
	if err := Renderer.RenderTriangle(graphics.LocalSpace, nil, nil, true); !errors.Is(err, NotImplemented) {
		test.Errorf("RenderTriangle returned %v, not %s", err, NotImplemented.Name())
	}
}
