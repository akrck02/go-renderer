package scene

import (
	"math"
	"testing"
)

// A built-in texture's gain, worked out from how many pixels have each grey, brings its mean in
// linear light, pixel by pixel, to 1 within float32's precision.
func TestABuiltInTexturesGainBringsItsMeanToOne(test *testing.T) {
	const float32Precision = 1e-6
	for _, name := range BuiltInTextureNames() {
		texture, _ := BuiltInTexture(name)
		if mean := float64(texture.Gain) * meanLinearBrightness(texture); math.Abs(mean-1) > float32Precision {
			test.Errorf("%s averages %.9f with its gain, want 1", name, mean)
		}
	}
}
