package water

import (
	"math"
	"testing"
)

// A sea given only its size has every length and depth worked out from it, as the settings'
// comments say, whether the others are left at zero, are not numbers or are infinite; one of no
// size has the waves of one 1000 wide.
func TestEachMeasureLeftAtZeroTakesItsDefault(test *testing.T) {
	notANumber, infinite := float32(math.NaN()), float32(math.Inf(1))
	for name, settings := range map[string]SeaSettings{"left at zero": {Size: 4000},
		"not a number": {Size: 4000, WaveLength: notANumber, FloorDepth: notANumber, ColorDepth: notANumber, ShoreFade: notANumber},
		"infinite":     {Size: 4000, WaveLength: infinite, FloorDepth: infinite, ColorDepth: infinite, ShoreFade: infinite}} {
		floor, color, shore := depthsOf(settings)
		if length := waveLengthOf(settings); length != 2 || floor != 8 || color != 1 || shore != 0.05 {
			test.Errorf("measures %s: wave %v, floor %v, colour %v, shore %v; want 2, 8, 1 and 0.05",
				name, length, floor, color, shore)
		}
	}
	if length := River(infinite).Parameters[measuresParameter][0]; length != 1 {
		test.Errorf("a river of infinite waves has waves %v long, want 1", length)
	}
	if length := NewSea(SeaSettings{}).WaveLength(); length != 0.5 {
		test.Errorf("a sea of no size has waves %v long, want 0.5", length)
	}
}

// A measure given, however small, is kept: a model's sea measured in kilometres has waves and
// depths under one unit, which must not be taken for unset.
func TestASmallMeasureGivenIsKept(test *testing.T) {
	settings := SeaSettings{Size: 0.5, WaveLength: 0.25, FloorDepth: 0.5, ColorDepth: 0.125, ShoreFade: 0.0625}
	floor, color, shore := depthsOf(settings)
	if length := waveLengthOf(settings); length != 0.25 || floor != 0.5 || color != 0.125 || shore != 0.0625 {
		test.Errorf("wave %v, floor %v, colour %v, shore %v; want the 0.25, 0.5, 0.125 and 0.0625 given", length, floor, color, shore)
	}
	if length := NewSea(settings).WaveLength(); length != 0.25 {
		test.Errorf("a sea half a unit wide has waves %v long, want the 0.25 given", length)
	}
	if length := River(0.25).Parameters[measuresParameter][0]; length != 0.25 {
		test.Errorf("a river of waves 0.25 long has %v", length)
	}
}
