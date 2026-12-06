package viewer

import (
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// A scene.Scene literal is lit by daylight: its zero light means the default one
// (Environment.EffectiveLight), but only while every light field is zero; a light with any field
// set is kept as it is. The viewer's sun control writes SunDirection when the session starts
// (place, even with no -sun-azimuth or -sun-elevation), so the literal's light is no longer unset:
// it keeps its zero sun colour and ambient, and the scene the program handed the viewer is dark
// again from the first frame, the sun on the horizon with no colour.
func TestTheViewerKeepsALiteralScenesDaylight(test *testing.T) {
	test.Skip("hunter: the viewer's sun writes SunDirection on a literal scene, and EffectiveLight then keeps a black light (round 216)")
	world := &scene.Scene{}
	session := newViewer(world)
	session.start(DefaultOptions().Start)
	light, defaults := world.Environment.EffectiveLight(), scene.DefaultEnvironment()
	if light.SunColor != defaults.SunColor || light.Ambient != defaults.Ambient {
		test.Errorf("a literal scene opened in the viewer has a sun of %v and an ambient of %v; the default light has %v and %v",
			light.SunColor, light.Ambient, defaults.SunColor, defaults.Ambient)
	}
}
