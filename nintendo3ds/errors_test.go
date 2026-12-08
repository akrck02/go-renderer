package nintendo3ds

import (
	"strings"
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
		LightsUnlit:              "nintendo3ds.lights-unlit",
		ListsUnpainted:           "nintendo3ds.lists-unpainted",
	}
	for code, want := range codes {
		if code.Name() != want {
			test.Errorf("a code is named %s, want %s", code.Name(), want)
		}
	}
}

// A list that does not fit the GPU's memory is left unpainted at every frame it does not fit, and
// the program is told once, through the flat renderer's painter, with a code it can search for:
// not at every frame, which would fill the console, and not never, which would leave an
// interface missing with nothing said.
func TestAListWithNoRoomIsToldOnceThroughThePainter(test *testing.T) {
	painter := newTestFlatPainter(test)
	var warnings []string
	painter.Warn = func(message string) { warnings = append(warnings, message) }
	var unpainted toldOnce
	for range 3 {
		unpainted.tell(painter, ListsUnpainted)
	}
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], "nintendo3ds.lists-unpainted") {
		test.Errorf("a list with no room was told as %q, want nintendo3ds.lists-unpainted once", warnings)
	}
}
