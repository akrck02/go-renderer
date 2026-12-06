//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/gles"
)

// The browser answers the context's own largest texture side, and 32-bit indices, which every
// WebGL2 context reads.
func TestWebGLSaysWhatItsContextTakes(test *testing.T) {
	context := js.Global().Call("eval", `({getParameter: (name) => name === 0x0D33 ? 4096 : null})`)
	limits := (&WebGL{context: context}).Limits()
	if want := (gles.Limits{LargestTextureSide: 4096, ReadsLargeIndices: true}); limits != want {
		test.Errorf("WebGL says %+v, want %+v", limits, want)
	}
}
