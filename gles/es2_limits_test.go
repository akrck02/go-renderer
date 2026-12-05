package gles

import (
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// GLSL ES 1.00 makes high precision optional in fragment shaders: a GPU without it (the Mali-400,
// the most common ES 2 only GPU) refuses a fragment shader that asks for it unguarded, and draws
// nothing. One that wants it must ask under GL_FRAGMENT_PRECISION_HIGH, and fall back to medium.
func TestNoFragmentShaderAsksForHighPrecisionUnguarded(test *testing.T) {
	test.Skip("hunter: the scene's fragment shader starts with an unguarded precision highp float, which GLSL ES 1.00 makes optional in fragment shaders: on an ES 2 GPU without it (Mali-400) the scene program does not compile (severity 2)")
	fake, _, _ := newTexturedScene(test)
	for _, source := range fake.sourcesWith("gl_FragColor") {
		if strings.Contains(source, "precision highp float") && !strings.Contains(source, "GL_FRAGMENT_PRECISION_HIGH") {
			test.Fatalf("a fragment shader asks for high precision unguarded:\n%s", source[:min(len(source), 120)])
		}
	}
}

// indexTypeRecorder records the type of the indices each indexed draw reads.
type indexTypeRecorder struct {
	*recorder
	kinds []Enum
}

func (fake *indexTypeRecorder) DrawElements(mode Enum, count int, kind Enum, offset int) {
	fake.kinds = append(fake.kinds, kind)
	fake.recorder.DrawElements(mode, count, kind, offset)
}

// unsignedShort is GL_UNSIGNED_SHORT, the only index type every OpenGL ES 2 GPU reads.
const unsignedShort Enum = 0x1403

// OpenGL ES 2 reads 32-bit indices only with OES_element_index_uint, which some ES 2 GPUs lack (the
// Mali-400): a mesh small enough for 16-bit indices must be drawn with them there.
func TestASmallMeshIsDrawnWithIndicesEveryES2GPUReads(test *testing.T) {
	test.Skip("hunter: every indexed mesh is drawn with GL_UNSIGNED_INT, which OpenGL ES 2 reads only with OES_element_index_uint; on an ES 2 phone without it (Mali-400) every indexed draw fails with an invalid enum and nothing is drawn (severity 2)")
	fake := &indexTypeRecorder{recorder: newRecorder()}
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{}, nil)}
	renderer.Draw(world, lens, 640, 480)
	if len(fake.kinds) == 0 {
		test.Fatal("the triangle was not drawn with indices")
	}
	for _, kind := range fake.kinds {
		if kind != unsignedShort {
			test.Fatalf("a three-vertex mesh was drawn with indices of type %#x, want GL_UNSIGNED_SHORT", kind)
		}
	}
}
