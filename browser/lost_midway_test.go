//go:build js && wasm

package browser

import (
	"errors"
	"fmt"
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/gles"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
)

// Hunter q, round 104: a WebGL context the browser takes away part way through, after 0d3ab43
// made shaders over a lost context fail to compile with an error instead of a panic.

// losableContext is a WebGL2 context that draws nothing and can be lost: set lost (or name the
// call that loses it in loseAt) and from then on it makes nothing (create* give null), answers
// nothing, and throws a TypeError for a null shader or program where WebGL's interface requires
// one, as browsers do lost or not.
const losableContext = `(() => {
	const needsObject = new Set(["shaderSource", "compileShader", "getShaderParameter",
		"getShaderInfoLog", "attachShader", "detachShader", "linkProgram", "getProgramParameter",
		"getProgramInfoLog", "getUniformLocation", "getAttribLocation", "bindAttribLocation",
		"validateProgram", "getUniformBlockIndex", "uniformBlockBinding", "getActiveUniform"]);
	const answers = {getShaderParameter: true, getProgramParameter: true, getParameter: 4096};
	const state = {lost: false, loseAt: "", isContextLost() { return state.lost; }};
	return new Proxy(state, {get(target, name) {
		if (name in target) return target[name];
		return target[name] = function(...values) {
			if (name === state.loseAt) state.lost = true;
			const checked = name === "attachShader" || name === "detachShader" ? values.slice(0, 2) : values.slice(0, 1);
			if (needsObject.has(name) && checked.some((value) => value === null)) {
				throw new TypeError("Failed to execute '" + name + "': parameter is not of type 'WebGLShader' or 'WebGLProgram'");
			}
			if (state.lost) return null;
			const makes = name.startsWith("create") || name === "getUniformLocation";
			return makes ? {} : (name in answers ? answers[name] : null);
		};
	}});
})()`

// webglOver makes the binding over a context of the page's own.
func webglOver(context js.Value) *WebGL {
	webgl := &WebGL{context: context, objects: map[uint32]js.Value{},
		matrix: js.Global().Get("Float32Array").New(16), matrix3: js.Global().Get("Float32Array").New(9)}
	webgl.matrixBytes = js.Global().Get("Uint8Array").New(webgl.matrix.Get("buffer"))
	webgl.matrix3Bytes = js.Global().Get("Uint8Array").New(webgl.matrix3.Get("buffer"))
	return webgl
}

// caught runs work and returns what it panicked with, or nil.
func caught(work func()) (panicked any) {
	defer func() { panicked = recover() }()
	work()
	return nil
}

// A context lost while a renderer is being made, after its shaders compiled and before its
// program is linked (a GPU reset that comes then), makes NewSceneRenderer and NewFlatRenderer
// fail with an error, as a context lost before they began does (0d3ab43), not panic.
func TestAContextLostWhileARendererIsMadeFailsWithAnError(test *testing.T) {
	test.Skip("hunter: a context lost after the shaders compiled gives a null program (createProgram), which the binding passes on to attachShader, so making a renderer still panics with a TypeError (severity 3, pre-existing; 0d3ab43 guards only the shaders)")
	for _, loseAt := range []string{"createProgram", "linkProgram"} {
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
			context := js.Global().Call("eval", losableContext)
			context.Set("loseAt", loseAt)
			var err error
			if panicked := caught(func() { err = make(webglOver(context)) }); panicked != nil {
				test.Errorf("lost at %s, the %s renderer panicked: %v", loseAt, name, fmt.Sprint(panicked))
				continue
			}
			if err == nil {
				test.Errorf("lost at %s, the %s renderer was made without an error", loseAt, name)
			}
		}
	}
}

// Between losing its context and getting it back, the page goes on drawing with the renderer it
// has: frames that upload what they have not drawn before (a new mesh, a picture, text, a blurred
// panel, whose objects the lost context gives as null) draw nothing and do not panic.
func TestFramesDrawnWhileTheContextIsLostDoNotPanic(test *testing.T) {
	context := js.Global().Call("eval", losableContext)
	renderer, err := gles.NewSceneRenderer(webglOver(context), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world := sample.Island()
	lens := camera.Lens{Position: graphics.Vector{0, 600, 900, 1}, Target: graphics.Vector{0, 0, 0, 1}, Up: graphics.Vector{0, 1, 0, 0}, Far: 20000}
	renderer.Draw(world, lens, 640, 480)
	context.Set("lost", true)
	list := &draw2d.List{}
	panel := draw2d.Rectangle{X: 20, Y: 20, Width: 200, Height: 100}
	list.Backdrop(panel, 12, 24)
	list.Rectangle(panel, 12, draw2d.MustHex("#ffffff20"), draw2d.Transparent, 0)
	list.Text("a harbour after the storm", 30, 60, 23, draw2d.Regular, draw2d.MustHex("#ffffff"))
	world.Overlay.Drawing = list
	picture := &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(8, 8)}}
	world.Nodes = append(world.Nodes, &scene.Node{Transform: graphics.Identity(), Mesh: &scene.Mesh{
		Positions: []float32{0, 0, 0, 100, 0, 0, 0, 0, 100}, Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0},
		Colors: []float32{1, 1, 1, 1, 1, 1, 1, 1, 1}, Material: picture}})
	for frame := range 3 {
		if panicked := caught(func() { renderer.Draw(world, lens, 640, 480) }); panicked != nil {
			test.Fatalf("frame %d over the lost context panicked: %v", frame, panicked)
		}
	}
}

// The error of a renderer made over a lost context is gles.shader-not-compiled, which a program
// can tell from others (0d3ab43).
func TestARendererMadeOverALostContextSaysItWithItsCode(test *testing.T) {
	context := js.Global().Call("eval", losableContext)
	context.Set("lost", true)
	_, err := gles.NewFlatRenderer(webglOver(context), overlay.Fonts{})
	if !errors.Is(err, gles.ShaderNotCompiled) {
		test.Errorf("made over a lost context: %v, want gles.shader-not-compiled", err)
	}
}
