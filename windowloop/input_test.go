package windowloop

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/input"
	"github.com/go-gl/glfw/v3.4/glfw"
)

func TestAWindowIsLaidOutByTheScaleItsFramebufferDoesNotCarry(test *testing.T) {
	cases := []struct {
		name                          string
		framebufferWidth, windowWidth int
		contentScale                  float32
		want                          float64
	}{
		{"X11 on a screen of twice the density", 2560, 2560, 2, 2},
		{"Wayland or macOS on a screen of twice the density", 2560, 1280, 2, 1},
		{"a screen that is not scaled", 1280, 1280, 1, 1},
		{"X11 at one and a half", 1920, 1920, 1.5, 1.5},
		{"a window not shown yet", 0, 0, 2, 1},
	}
	for _, each := range cases {
		if got := missingScale(each.framebufferWidth, each.windowWidth, each.contentScale); got != each.want {
			test.Errorf("%s: scale %v, want %v", each.name, got, each.want)
		}
	}
}

func TestPlusAndMinusAreKnownByTheCharacterTheyWriteOnAnyLayout(test *testing.T) {
	cases := []struct {
		name string
		key  glfw.Key
		want input.Key
	}{
		{"+ on a Spanish keyboard, where the US layout has ]", glfw.KeyRightBracket, input.KeyPlus},
		{"- on a Spanish keyboard, where the US layout has /", glfw.KeySlash, input.KeyMinus},
		{"= on a US keyboard, which writes + with Shift", glfw.KeyEqual, input.KeyPlus},
		{"the keypad's +, which has no name", glfw.KeyKPAdd, input.KeyPlus},
	}
	names := map[glfw.Key]string{glfw.KeyRightBracket: "+", glfw.KeySlash: "-", glfw.KeyEqual: "="}
	for _, each := range cases {
		if got, known := keyOf(each.key, names[each.key]); !known || got != each.want {
			test.Errorf("%s: read as %v (%v), want %v", each.name, got, known, each.want)
		}
	}
}

// A camera zooms with KeyPlus and KeyMinus. Many layouts write something else on the US = and -
// places, and GLFW names those keys by what they write (glfw.GetKeyName, as tried on Xvfb with the
// Spanish keys and a dead acute): read by their place, they zoomed. Android reads them as neither.
func TestAKeyOnTheUSPlusOrMinusPlaceThatWritesSomethingElseIsNeither(test *testing.T) {
	cases := []struct {
		name    string
		key     glfw.Key
		written string
	}{
		{"the Spanish ¡", glfw.KeyEqual, "¡"},
		{"the Spanish '", glfw.KeyMinus, "'"},
		{"the Swiss '", glfw.KeyMinus, "'"},
		{"the German ß", glfw.KeyMinus, "ß"},
		{"the Czech dead acute", glfw.KeyEqual, "´"},
	}
	for _, each := range cases {
		if got, known := keyOf(each.key, each.written); known {
			test.Errorf("%s: read as key %v, want none", each.name, got)
		}
	}
}

// A zoom that is not a positive, finite number would give the window NaN or zero sizes.
func TestAZoomThatIsNotAPositiveNumberIsRefused(test *testing.T) {
	for _, factor := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		SetZoom(factor)
		if Zoom() != 1 {
			test.Fatalf("SetZoom(%v) made the zoom %v, wanted it left at 1", factor, Zoom())
		}
	}
}
