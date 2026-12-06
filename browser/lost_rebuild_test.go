//go:build js && wasm

package browser

import (
	"fmt"
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/gles"
	"github.com/akrck02/go-renderer/opengl/overlay"
)

// Hunter q, round 102: a WebGL context lost again while the program remakes its renderers
// (2596934's OnRestored), or lost when the page opens.

// lostContext is a WebGL2 context that is lost, as a browser's is between webglcontextlost and
// webglcontextrestored: it makes nothing (create* give null) and answers nothing, and, as every
// browser does whether the context is lost or not, it throws a TypeError for a null shader or
// program where WebGL's interface requires one (shaderSource(WebGLShader shader, ...)).
const lostContext = `(() => {
	const needsObject = new Set(["shaderSource", "compileShader", "getShaderParameter",
		"getShaderInfoLog", "attachShader", "detachShader", "linkProgram", "getProgramParameter",
		"getProgramInfoLog", "getUniformLocation", "getAttribLocation", "bindAttribLocation",
		"validateProgram", "getUniformBlockIndex", "uniformBlockBinding"]);
	return new Proxy({isContextLost() { return true; }}, {get(target, name) {
		if (name in target) return target[name];
		return target[name] = function(...values) {
			const checked = name === "attachShader" || name === "detachShader" ? values.slice(0, 2) : values.slice(0, 1);
			if (needsObject.has(name) && checked.some((value) => value === null)) {
				throw new TypeError("Failed to execute '" + name + "': parameter is not of type 'WebGLShader' or 'WebGLProgram'");
			}
			return null;
		};
	}});
})()`

// rendererOverLostContext makes a renderer over a lost context, and returns the error it gave or
// what it panicked with.
func rendererOverLostContext(make func(gles.Functions) error) (err error, panicked any) {
	webgl := &WebGL{context: js.Global().Call("eval", lostContext), objects: map[uint32]js.Value{},
		matrix: js.Global().Get("Float32Array").New(16), matrix3: js.Global().Get("Float32Array").New(9)}
	webgl.matrixBytes = js.Global().Get("Uint8Array").New(webgl.matrix.Get("buffer"))
	webgl.matrix3Bytes = js.Global().Get("Uint8Array").New(webgl.matrix3.Get("buffer"))
	defer func() { panicked = recover() }()
	return make(webgl), nil
}

// A context lost again while the program remakes its renderers in OnRestored (a GPU that resets
// twice, a phone that puts the tab aside again), or already lost when the page opens, makes
// NewSceneRenderer and NewFlatRenderer return an error the program can log and wait past, as
// web-island's and web-emoji's OnRestored do, not panic out of the page's event handler.
func TestARendererMadeOverALostContextFailsWithAnError(test *testing.T) {
	test.Skip("hunter: over a lost WebGL context, createShader gives null, and gles passes it on to shaderSource, which throws a TypeError, so NewSceneRenderer and NewFlatRenderer panic where OnRestored's remake expects an error (severity 3, pre-existing)")
	for name, make := range map[string]func(gles.Functions) error{
		"scene": func(functions gles.Functions) error {
			_, err := gles.NewSceneRenderer(functions, overlay.Fonts{})
			return err
		},
		"flat": func(functions gles.Functions) error {
			_, err := gles.NewFlatRenderer(functions, overlay.Fonts{})
			return err
		},
	} {
		err, panicked := rendererOverLostContext(make)
		if panicked != nil {
			test.Errorf("the %s renderer panicked over a lost context: %v", name, fmt.Sprint(panicked))
			continue
		}
		if err == nil {
			test.Errorf("the %s renderer was made over a lost context without an error", name)
		}
	}
}

// A context lost and given back twice (a GPU that resets again) is asked back each time and
// remakes the renderers each time, with nothing of either lost context kept.
func TestAContextLostTwiceIsAskedBackAndRemadeTwice(test *testing.T) {
	webgl := webglOnFakePage(test)
	remade := 0
	webgl.OnRestored(func() {
		remade++
		webgl.CreateBuffer() // the remade renderer's own
	})
	webgl.CreateBuffer()
	for loss := range 2 {
		lost := js.Global().Call("eval", `({defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }})`)
		sendToPage("webglcontextlost", lost)
		if !lost.Get("defaultPrevented").Bool() {
			test.Errorf("loss %d was not asked back", loss+1)
		}
		sendToPage("webglcontextrestored", js.Global().Get("Object").New())
		if remade != loss+1 {
			test.Errorf("after restore %d the renderers were remade %d times", loss+1, remade)
		}
		if kept := len(webgl.objects); kept != 1 {
			test.Errorf("after restore %d the context keeps %d objects, want the remade renderer's one", loss+1, kept)
		}
	}
}
