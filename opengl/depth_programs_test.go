package opengl

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
)

// Casters that alternate masked and opaque are drawn opaque first, then masked, each once, so a
// depth pass puts each of its two programs in use once instead of once a caster.
func TestDepthPassesDrawEveryCasterOnceGroupedByProgram(test *testing.T) {
	cutoffs := []float32{0.5, 0, 0.5, 0, 0.3, 0}
	commands := make([]sceneplan.Command, len(cutoffs))
	for index, cutoff := range cutoffs {
		commands[index].Material = &scene.Material{AlphaCutoff: cutoff}
	}
	var drawn []float32
	(&depthPrograms{}).eachInProgramOrder(commands, func(command sceneplan.Command) {
		drawn = append(drawn, command.Material.AlphaCutoff)
	})
	if want := []float32{0, 0, 0, 0.5, 0.5, 0.3}; !slices.Equal(drawn, want) {
		test.Errorf("casters of cutoffs %v were drawn as %v, want %v", cutoffs, drawn, want)
	}
}
