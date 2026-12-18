package metal

import "testing"

func TestEachCodeHasItsOwnName(test *testing.T) {
	names := map[string]string{
		Unavailable.Name():       "metal.unavailable",
		ShaderNotCompiled.Name(): "metal.shader-not-compiled",
		NothingCaptured.Name():   "metal.nothing-captured",
		WindowNotOpened.Name():   "metal.window-not-opened",
		FrameNotSaved.Name():     "metal.frame-not-saved",
		NotImplemented.Name():    "metal.not-implemented",
		PictureShrunk.Name():     "metal.picture-shrunk",
	}
	for got, want := range names {
		if got != want {
			test.Errorf("a code is named %s, want %s", got, want)
		}
	}
	if len(names) != 7 {
		test.Error("two codes share a name")
	}
}
