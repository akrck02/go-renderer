package nintendo3ds

import "github.com/akrck02/go-renderer/failure"

// The vertex shaders in shaders/ are written in the PICA200's assembly (.v.pica) and assembled by
// devkitPro's picasso into the binaries (.shbin) the renderers embed. The binaries stay in git:
// go:embed needs them to build, and a program that imports this package should not need
// devkitPro. After changing a source, run go generate ./platform/nintendo3ds with picasso on the
// PATH.
//
//go:generate picasso -o shaders/scene.shbin shaders/scene.v.pica
//go:generate picasso -o shaders/baked.shbin shaders/baked.v.pica
//go:generate picasso -o shaders/bakedtextured.shbin shaders/bakedtextured.v.pica
//go:generate picasso -o shaders/quad.shbin shaders/quad.v.pica

// checkShaderBinary refuses a binary citro3d cannot be handed: an empty one has no first byte to
// point it at. A binary citro3d cannot parse is refused by LoadShader itself.
func checkShaderBinary(binary []byte) error {
	if len(binary) == 0 {
		return failure.Wrap(InvalidShader, "empty", nil)
	}
	return nil
}

// floatsPerVertex is how many floats a vertex of attributes of these sizes takes, checked against
// the values: InvalidVertices when there are none, or they do not make whole vertices.
func floatsPerVertex(values []float32, sizes []uint8) (int, error) {
	floats := 0
	for _, size := range sizes {
		floats += int(size)
	}
	if floats == 0 || len(values) == 0 || len(values)%floats != 0 {
		return 0, InvalidVertices
	}
	return floats, nil
}
