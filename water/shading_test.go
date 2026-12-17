package water

import (
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// The river and the waterfall are drawn by their own shadings in every language, turn opaque in
// thick fog as all water does, and a chip without fragment shaders draws the river as it draws
// the sea.
func TestRiversAndWaterfallsCarryTheirOwnShading(test *testing.T) {
	for _, shading := range []*scene.Shading{River(2), Waterfall(), NewSea(SeaSettings{}).Shading()} {
		sources := shading.Sources
		if sources.OpenGL == "" || sources.OpenGLES == "" || sources.Metal == "" || !shading.OpaqueInFog {
			test.Errorf("%s lacks a source, or stays clear in the fog", shading.Name)
		}
	}
	if River(0).Parameters[measuresParameter][0] != 1 {
		test.Error("a river given no wave length has none")
	}
	if River(2).Simple != NewSea(SeaSettings{}).Shading().Simple {
		test.Error("the 3DS draws the river unlike the sea")
	}
}

// A sea starts at its tide's own angle.
func TestASeaStartsAtItsTidesAngle(test *testing.T) {
	tide := &Tide{MaximumX: 1, MaximumZ: 1, Columns: 1, Rows: 1, InPhase: []float32{0}, InQuadrature: []float32{0}, Angle: 0.5}
	if angle := NewSea(SeaSettings{Tide: tide}).TideAngle(); angle != 0.5 {
		test.Errorf("the tide starts at %v radians, want 0.5", angle)
	}
}
