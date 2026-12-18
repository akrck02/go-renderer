package scene

import "testing"

// A backend uploads a data texture only when its values fill its grid; one that would read past
// them, or has no cells, is left out, and the shading reads zeros.
func TestADataTextureIsReadableOnlyWhenItsValuesFillItsGrid(test *testing.T) {
	cases := []struct {
		name     string
		texture  DataTexture
		readable bool
	}{
		{"two by two in two channels", DataTexture{Columns: 2, Rows: 2, Channels: 2, Values: make([]float32, 8)}, true},
		{"one value short", DataTexture{Columns: 2, Rows: 2, Channels: 2, Values: make([]float32, 7)}, false},
		{"no columns", DataTexture{Rows: 2, Channels: 1, Values: make([]float32, 2)}, false},
		{"no channels", DataTexture{Columns: 1, Rows: 1, Values: make([]float32, 1)}, false},
		{"five channels", DataTexture{Columns: 1, Rows: 1, Channels: 5, Values: make([]float32, 5)}, false},
		{"more values than the grid holds", DataTexture{Columns: 3, Rows: 2, Channels: 4, Values: make([]float32, 30)}, true},
		{"a row short in four channels", DataTexture{Columns: 3, Rows: 2, Channels: 4, Values: make([]float32, 23)}, false},
		{"negative rows", DataTexture{Columns: 2, Rows: -2, Channels: 1, Values: make([]float32, 4)}, false},
		{"negative channels", DataTexture{Columns: 1, Rows: 1, Channels: -1, Values: make([]float32, 1)}, false},
		{"no values", DataTexture{Columns: 1, Rows: 1, Channels: 1}, false},
		{"sides whose product wraps", DataTexture{Columns: 1 << 20, Rows: 1 << 20, Channels: 1, Values: make([]float32, 4)}, false},
	}
	for _, each := range cases {
		if readable := each.texture.Readable(); readable != each.readable {
			test.Errorf("%s: readable %v, want %v", each.name, readable, each.readable)
		}
	}
}
