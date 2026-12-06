//go:build js && wasm

package browser

import (
	"errors"
	"testing"
)

func TestAPageWithoutTheCanvasIsCanvasNotFound(test *testing.T) {
	fakePage(test)
	if _, err := OpenCanvas("no-such-canvas"); !errors.Is(err, CanvasNotFound) {
		test.Fatalf("%v, not %s", err, CanvasNotFound.Name())
	}
}

func TestEachCodeHasItsOwnName(test *testing.T) {
	if CanvasNotFound.Name() != "browser.canvas-not-found" || WebGL2Missing.Name() != "browser.webgl2-missing" ||
		CursorLockRefused.Name() != "browser.cursor-lock-refused" || FramePanicked.Name() != "browser.frame-panicked" ||
		RemakePanicked.Name() != "browser.remake-panicked" {
		test.Fatal("a code lost its name")
	}
}
