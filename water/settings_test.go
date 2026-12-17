package water

import (
	"math"
	"testing"
)

// A sea given only its size has every length and depth worked out from it, as the settings'
// comments say, whether the others are left at zero or are not numbers; one of no size has the
// waves of one 1000 wide.
func TestEachMeasureLeftAtZeroTakesItsDefault(test *testing.T) {
	notANumber := float32(math.NaN())
	for name, settings := range map[string]SeaSettings{"left at zero": {Size: 4000},
		"not a number": {Size: 4000, WaveLength: notANumber, FloorDepth: notANumber, ColorDepth: notANumber, ShoreFade: notANumber}} {
		floor, color, shore := depthsOf(settings)
		if length := waveLengthOf(settings); length != 2 || floor != 8 || color != 1 || shore != 0.05 {
			test.Errorf("measures %s: wave %v, floor %v, colour %v, shore %v; want 2, 8, 1 and 0.05",
				name, length, floor, color, shore)
		}
	}
	if length := NewSea(SeaSettings{}).WaveLength(); length != 0.5 {
		test.Errorf("a sea of no size has waves %v long, want 0.5", length)
	}
}
