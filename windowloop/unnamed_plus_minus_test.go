package windowloop

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
	"github.com/go-gl/glfw/v3.4/glfw"
)

// glfw.GetKeyName gives no name when the platform cannot tell what a key writes: X11 without
// its keyboard extension (XKB), or a Wayland keyboard whose layout or symbol it fails to read.
// Then nothing is known of the layout, and the = and - keys, read by their place before
// b069bdc, are not read at all: a camera no longer zooms from the main keys.
func TestTheUSPlusAndMinusKeysStillZoomWhenGLFWCannotNameThem(test *testing.T) {
	test.Skip("hunter: with no key name from GLFW, the US = and - keys are no key at all, so the keyboard no longer zooms (severity 1, regression b069bdc)")
	unnamed := "" // what glfw.GetKeyName returns when it cannot name a key
	cases := []struct {
		key  glfw.Key
		want input.Key
	}{{glfw.KeyEqual, input.KeyPlus}, {glfw.KeyMinus, input.KeyMinus}}
	for _, each := range cases {
		if got, known := keyOf(each.key, unnamed); !known || got != each.want {
			test.Errorf("GLFW key %v with no name: read as %v (known %v), want %v", each.key, got, known, each.want)
		}
	}
}
