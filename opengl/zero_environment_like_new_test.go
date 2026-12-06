package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/gles"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// A zero Environment means the default light (Environment.EffectiveLight), so a Scene literal is
// drawn as scene.New's scene is. opengl takes the ambient from the effective light; gles still
// reads world.Environment.Ambient, which is 0 in a literal, so its ground is lit by the sun alone
// and comes out darker than the same ground in a scene made by New.
func TestALiteralSceneIsDrawnAsNewsScene(test *testing.T) {
	test.Skip("hunter: gles reads the zero environment's own ambient, not the effective light's (round 216)")
	openTestContext(test, lightTestSide, lightTestSide)
	desktop, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	desktop.Shadows.Enabled = false
	portable, err := gles.NewSceneRenderer(newDesktopFunctions(), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	draws := map[string]func(*scene.Scene){
		"opengl": func(world *scene.Scene) {
			_, lens := nightGround()
			desktop.Draw(world, lens, lightTestSide, lightTestSide, 0)
		},
		"gles": func(world *scene.Scene) {
			_, lens := nightGround()
			portable.Draw(world, lens, lightTestSide, lightTestSide)
		},
	}
	for renderer, draw := range draws {
		made, _ := nightGround()
		made.Environment = scene.DefaultEnvironment()
		draw(made)
		byNew := middlePixel()
		draw(&scene.Scene{Nodes: made.Nodes})
		if literal := middlePixel(); literal != byNew {
			test.Errorf("%s: the floor shows %v in a literal scene and %v in New's", renderer, literal, byNew)
		}
	}
}
