package nintendo3ds

import (
	"testing"

	"github.com/akrck02/go-renderer/failure"
)

func TestEachCodeHasItsOwnName(test *testing.T) {
	codes := map[*failure.Code]string{
		ScreenNotOpened:          "nintendo3ds.screen-not-opened",
		InvalidShader:            "nintendo3ds.invalid-shader",
		InvalidVertices:          "nintendo3ds.invalid-vertices",
		OutOfLinearMemory:        "nintendo3ds.out-of-linear-memory",
		TextureLosesTransparency: "nintendo3ds.texture-loses-transparency",
		PicturesTooLarge:         "nintendo3ds.pictures-too-large",
		AtlasTooLarge:            "nintendo3ds.atlas-too-large",
		LightsUnlit:              "nintendo3ds.lights-unlit",
	}
	for code, want := range codes {
		if code.Name() != want {
			test.Errorf("a code is named %s, want %s", code.Name(), want)
		}
	}
}
