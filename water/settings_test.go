package water

import "testing"

// A sea given only its size has every length and depth worked out from it, as the settings'
// comments say, and one of no size still has waves.
func TestEachMeasureLeftAtZeroTakesItsDefault(test *testing.T) {
	settings := SeaSettings{Size: 4000}
	measures := map[string][2]float32{
		"wave length": {waveLengthOf(settings), 2},
		"floor depth": {floorDepthOf(settings), 8},
		"color depth": {colorDepthOf(settings), 1},
		"shore fade":  {shoreFadeOf(settings), 0.05},
	}
	for name, measure := range measures {
		if measure[0] != measure[1] {
			test.Errorf("the %s is %v, want %v", name, measure[0], measure[1])
		}
	}
	if length := waveLengthOf(SeaSettings{}); length != 1 {
		test.Errorf("a sea of no size has waves %v long, want 1", length)
	}
}
