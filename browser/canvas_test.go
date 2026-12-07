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
