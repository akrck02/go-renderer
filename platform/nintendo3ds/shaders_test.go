package nintendo3ds

import (
	"errors"
	"testing"
)

// A program that hands LoadShader nothing (a file embedded empty) can tell it from a GPU that
// refused the shader only by the code.
func TestAnEmptyShaderBinaryIsInvalidShader(test *testing.T) {
	if err := checkShaderBinary(nil); !errors.Is(err, InvalidShader) {
		test.Errorf("an empty binary gave %v, want InvalidShader", err)
	}
	if err := checkShaderBinary([]byte{1}); err != nil {
		test.Errorf("a binary with bytes gave %v, want none", err)
	}
}

// NewVertexBuffer refuses values that do not make whole vertices before it touches the GPU's
// memory, with a code a program can check.
func TestValuesThatDoNotMakeWholeVerticesAreInvalidVertices(test *testing.T) {
	positionAndColour := []uint8{3, 4}
	cases := []struct {
		values []float32
		sizes  []uint8
	}{
		{make([]float32, 13), positionAndColour}, // one vertex and six values over
		{nil, positionAndColour},                 // no vertex at all
		{make([]float32, 7), nil},                // no attribute to read them as
	}
	for _, sample := range cases {
		if _, err := floatsPerVertex(sample.values, sample.sizes); !errors.Is(err, InvalidVertices) {
			test.Errorf("%d values of sizes %v gave %v, want InvalidVertices", len(sample.values), sample.sizes, err)
		}
	}
	if floats, err := floatsPerVertex(make([]float32, 14), positionAndColour); floats != 7 || err != nil {
		test.Errorf("two whole vertices gave %d floats each and %v, want 7 and none", floats, err)
	}
}
