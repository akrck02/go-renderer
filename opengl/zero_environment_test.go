package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/gles"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// scene.Scene is a struct a program fills itself, and Go's way is that a literal works: scene's
// own fields say what their zero means (VerticalScale 0 = 1, Sky nil = DefaultSky, FogFar 0 = no
// fog). The light does not: a Scene{} literal, not made by scene.New, has no sun, no sky colour
// and no ambient, and both desktop renderers draw a lit floor, and the sky round it, all black,
// with nothing to say why. The Scene's comment does not send a program to New. A scene whose
// environment is left zero shows its lit ground.
func TestAZeroEnvironmentStillShowsLitGround(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	desktop, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	portable, err := gles.NewSceneRenderer(newDesktopFunctions(), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	draws := map[string]func(*scene.Scene, viewpoint.Lens){
		"opengl": func(world *scene.Scene, lens viewpoint.Lens) {
			desktop.Draw(world, lens, lightTestSide, lightTestSide, 0)
		},
		"gles": func(world *scene.Scene, lens viewpoint.Lens) {
			portable.Draw(world, lens, lightTestSide, lightTestSide)
		},
	}
	for renderer, draw := range draws {
		made, lens := nightGround()
		draw(&scene.Scene{Nodes: made.Nodes}, lens)
		if shown := middlePixel(); shown[0] == 0 && shown[1] == 0 && shown[2] == 0 {
			test.Errorf("%s: a lit floor in a scene with a zero environment shows %v", renderer, shown)
		}
	}
}

// gles lights a zero environment wholly as the default light, its ambient as well as its sun: a
// scene left zero draws as one given that light outright.
func TestGlesDrawsAZeroEnvironmentAsTheDefaultLight(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	portable, err := gles.NewSceneRenderer(newDesktopFunctions(), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	made, lens := nightGround()
	zero := &scene.Scene{Nodes: made.Nodes}
	portable.Draw(zero, lens, lightTestSide, lightTestSide)
	unset := middlePixel()
	given := &scene.Scene{Nodes: made.Nodes, Environment: zero.Environment.EffectiveLight()}
	portable.Draw(given, lens, lightTestSide, lightTestSide)
	if shown := middlePixel(); shown != unset {
		test.Errorf("a zero environment shows %v, the default light given outright %v", unset, shown)
	}
}
