//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/backend/gles"
)

// pixelKindContext is a WebGL2 context that keeps what kind of array the last texImage2D was
// given its pixels in, and how many elements it held.
const pixelKindContext = `(() => {
	const state = {pixelArray: "", pixelCount: 0};
	return new Proxy(state, {get(target, name) {
		if (name in target) return target[name];
		return target[name] = function(...values) {
			if (name === "texImage2D") {
				const pixels = values[values.length - 1];
				state.pixelArray = pixels === null ? "null" : pixels.constructor.name;
				state.pixelCount = pixels === null ? 0 : pixels.length;
			}
			return name.startsWith("create") ? {} : null;
		};
	}});
})()`

// WebGL2 takes HALF_FLOAT pixels only as a Uint16Array: given bytes, it refuses the upload, and a
// shading's data texture (a tide's grid) would read zeros on a web page.
func TestHalfFloatPixelsReachWebGLAsAUint16Array(test *testing.T) {
	context := js.Global().Call("eval", pixelKindContext)
	webgl := webglOver(context)
	cases := []struct {
		kind  gles.Enum
		array string
		count int
	}{
		{gles.HalfFloat, "Uint16Array", 4},
		{gles.UnsignedByte, "Uint8Array", 8},
	}
	for _, each := range cases {
		webgl.SetTextureImage(gles.Texture2D, 0, gles.RGBA, 1, 1, gles.RGBA, each.kind, make([]byte, 8))
		if array, count := context.Get("pixelArray").String(), context.Get("pixelCount").Int(); array != each.array || count != each.count {
			test.Errorf("pixels of kind %#x reached WebGL as a %s of %d, want a %s of %d", each.kind, array, count, each.array, each.count)
		}
	}
}
