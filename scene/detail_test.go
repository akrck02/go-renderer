package scene

import "testing"

func TestLevelForScreenSizePicksTheCoarsestThatFits(test *testing.T) {
	low, far := &Mesh{Name: "low"}, &Mesh{Name: "far"}
	mesh := &Mesh{Details: []DetailLevel{{Mesh: low, ScreenSize: 0.05}, {Mesh: far, ScreenSize: 0.01}}}
	cases := map[float32]int{0.2: 0, 0.05: 0, 0.03: 1, 0.005: 2}
	for screenSize, expected := range cases {
		if level := mesh.LevelForScreenSize(screenSize); level != expected {
			test.Errorf("screen size %v: level %d, expected %d", screenSize, level, expected)
		}
	}
	if mesh.Level(2) != far || mesh.Level(0) != mesh || mesh.Level(9) != far {
		test.Errorf("Level returns the wrong mesh")
	}
}

// A level of detail is used below its threshold, not at it.
func TestALevelStartsJustBelowItsScreenSize(test *testing.T) {
	mesh := &Mesh{Details: []DetailLevel{{ScreenSize: 0.5}, {ScreenSize: 0.1}}}
	for _, sample := range []struct {
		size  float32
		level int
	}{{1, 0}, {0.5, 0}, {0.4999, 1}, {0.1, 1}, {0.0999, 2}, {0, 2}} {
		if level := mesh.LevelForScreenSize(sample.size); level != sample.level {
			test.Errorf("at a screen size of %v: level %d, want %d", sample.size, level, sample.level)
		}
	}
}
