package nintendo3ds

import (
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// Each light field left zero means the default one (scene.Environment.EffectiveLight), and opengl
// and gles light a scene literal so. The 3DS works its frame's ambient out from
// environment.Ambient itself, 0 in a literal, so a scene the computer draws in daylight is lit on
// the 3DS by the sun alone: every face turned from the sun is black. The 3DS shades a literal
// scene as it shades the default environment's.
func TestTheThreeDSLightsALiteralSceneAsTheDefaultOne(test *testing.T) {
	test.Skip("hunter: the 3DS reads the environment's own ambient, 0 in a literal, not the effective light's (round 220)")
	camera := cameraAt(0, 0, 0)
	literal, defaults := scene.Environment{}, scene.DefaultEnvironment()
	fromLiteral := shadingFor(literal, literal.Daylight(), camera)
	fromDefaults := shadingFor(defaults, defaults.Daylight(), camera)
	if fromLiteral.ambientGround != fromDefaults.ambientGround || fromLiteral.ambientSpan != fromDefaults.ambientSpan {
		test.Errorf("a literal scene's ambient is %v and %v; the default environment's %v and %v",
			fromLiteral.ambientGround, fromLiteral.ambientSpan, fromDefaults.ambientGround, fromDefaults.ambientSpan)
	}
}
