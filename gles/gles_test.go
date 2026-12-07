package gles

import (
	"errors"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint"
)

func TestShadersAreOpenGLESTwo(test *testing.T) {
	for name, source := range map[string]string{
		"quad vertex": quadVertexShader, "quad fragment": quadFragmentShader,
		"scene vertex": sceneVertexShader, "scene fragment": sceneFragmentShader,
		"backdrop vertex": backdropVertexShader, "backdrop fragment": backdropBlurShader,
		"light vertex": lightVertexShader, "light fragment": lightFragmentShader, "light multiply fragment": lightMultiplyShader,
		"light area vertex": lightAreaVertexShader,
	} {
		if !strings.HasPrefix(source, "#version 100\n") {
			test.Errorf("%s shader does not start with the GLSL ES 1.00 version line", name)
		}
		for _, newer := range []string{"layout(", " in ", " out ", "texture(", "inverse("} {
			if strings.Contains(source, newer) {
				test.Errorf("%s shader uses %q, which OpenGL ES 2 does not have", name, strings.TrimSpace(newer))
			}
		}
		if strings.Contains(name, "fragment") && !strings.Contains(source, "precision ") {
			test.Errorf("%s shader has no default precision, which OpenGL ES requires", name)
		}
		if strings.Contains(source, "\x00") {
			test.Errorf("%s shader holds a zero byte", name)
		}
	}
}

// Atlases are thousands of pixels wide; read in mediump, as phones give it, glyphs come out cut.
func TestAtlasesAreReadInHighPrecisionWhereThePhoneHasIt(test *testing.T) {
	highPrecision := "#ifdef GL_FRAGMENT_PRECISION_HIGH\nvarying highp vec2 atlasCoordinate;\nvarying highp vec2 pictureCoordinate;\n#else"
	if !strings.Contains(quadFragmentShader, highPrecision) {
		test.Fatal("the quad fragment shader does not read atlas and picture coordinates in highp where the phone has it")
	}
}

func TestACompileErrorIsReported(test *testing.T) {
	fake := newRecorder()
	fake.failCompile = true
	_, err := NewFlatRenderer(fake, overlay.Fonts{})
	if !errors.Is(err, ShaderNotCompiled) || !strings.Contains(err.Error(), "broken on purpose") {
		test.Fatalf("error = %v, want %s with the compiler's log", err, ShaderNotCompiled.Name())
	}
}

func TestALinkErrorIsReported(test *testing.T) {
	fake := newRecorder()
	fake.failLink = true
	_, err := NewFlatRenderer(fake, overlay.Fonts{})
	if !errors.Is(err, ProgramNotLinked) || !strings.Contains(err.Error(), "broken on purpose") {
		test.Fatalf("error = %v, want %s with the linker's log", err, ProgramNotLinked.Name())
	}
}

func islandCamera() viewpoint.Lens {
	return viewpoint.Lens{Position: graphics.Vector{0, 600, 900, 1}, Target: graphics.Vector{0, 0, 0, 1}, Up: graphics.Vector{0, 1, 0, 0}, Far: 20000}
}

func TestTheSceneRendererDrawsTheSampleIsland(test *testing.T) {
	fake := newRecorder()
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world := sample.Island()
	renderer.Draw(world, islandCamera(), 1280, 800)
	// the ground, the water and the other meshes, and the forest in a few batches
	if len(fake.draws) < 5 || len(fake.draws) > 60 {
		test.Fatalf("draw calls = %d, want the meshes and a call per batch of trees", len(fake.draws))
	}
	if fake.bufferUploads[ElementArrayBuffer] == 0 {
		test.Fatal("no index buffer was uploaded")
	}
}

func TestMeshesAreUploadedOnce(test *testing.T) {
	fake := newRecorder()
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world := sample.Island()
	renderer.Draw(world, islandCamera(), 1280, 800)
	fake.forget()
	renderer.Draw(world, islandCamera(), 1280, 800)
	if uploads := fake.bufferUploads[ElementArrayBuffer]; uploads != 0 {
		test.Fatalf("index uploads on the second frame = %d, want 0", uploads)
	}
	if len(fake.draws) == 0 {
		test.Fatal("the second frame drew nothing")
	}
}

func TestADirtyMeshIsUploadedAgain(test *testing.T) {
	fake := newRecorder()
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world := sample.Island()
	renderer.Draw(world, islandCamera(), 1280, 800)
	world.Nodes[0].Mesh.Dirty = true
	fake.forget()
	renderer.Draw(world, islandCamera(), 1280, 800)
	if fake.bufferUploads[ElementArrayBuffer] != 1 {
		test.Fatalf("index uploads = %d, want the changed mesh once", fake.bufferUploads[ElementArrayBuffer])
	}
}

func TestAttributesAreBoundBeforeLinking(test *testing.T) {
	fake := newRecorder()
	if _, err := NewSceneRenderer(fake, overlay.Fonts{}); err != nil {
		test.Fatal(err)
	}
	// the scene's program, then the quads' two: the screen's and the linear one
	want := append(append(append([]string{}, sceneAttributes...), quadAttributes...), quadAttributes...)
	if strings.Join(fake.attributes, ",") != strings.Join(want, ",") {
		test.Fatalf("attributes bound = %v, want %v", fake.attributes, want)
	}
}

func TestANewRendererUploadsTheMeshesAgain(test *testing.T) {
	world := sample.Island()
	first, err := NewSceneRenderer(newRecorder(), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	first.Draw(world, islandCamera(), 1280, 800)
	// a phone came back from the background: a new graphics context, a new renderer
	fake := newRecorder()
	second, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	second.Draw(world, islandCamera(), 1280, 800)
	if fake.bufferUploads[ElementArrayBuffer] == 0 {
		test.Fatal("the new renderer drew the ground with the old context's buffers")
	}
}

func TestASecondFrameSendsOnlyWhatChanged(test *testing.T) {
	fake := newRecorder()
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world := sample.Island()
	renderer.Draw(world, islandCamera(), 1280, 800)
	firstValues := fake.uniformValues
	fake.forget()
	renderer.Draw(world, islandCamera(), 1280, 800)
	// every call is a trip through the bindings: x/mobile's crosses threads every three calls. What
	// is left changes from one draw to the next (a material's colour and kind)
	if fake.uniformValues >= firstValues {
		test.Fatalf("uniform values sent: %d on the first frame, %d on the same frame again; want fewer", firstValues, fake.uniformValues)
	}
	// the three both programs read stay on; the quads' own two (pictures and backdrop) go on for
	// the overlay and off after, and the UVs once, for the textured draws, which come together
	if fake.enables > 3 {
		test.Fatalf("vertex attributes switched on %d times again; want only the quads' own two and the UVs", fake.enables)
	}
}
