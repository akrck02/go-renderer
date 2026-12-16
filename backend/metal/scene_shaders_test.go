package metal

import (
	"strings"
	"testing"
)

// A model or instance flattened along one axis (a scale of 0: a decal, a card grown from nothing)
// has a determinant of 0. OpenGL turns its normals by cofactors (sceneplan.NormalMatrix, and the
// shader's cofactors for instances), which need no division, so it is lit as it was. Metal's
// shader must not divide by that determinant either, or its normals become NaN and the surface
// is shaded black or not at all.
func TestAFlattenedModelsNormalsAreNotDividedByItsDeterminant(test *testing.T) {
	if strings.Contains(sceneShaderSource, "/ determinant") {
		test.Error("the scene shader divides normals by the model's determinant, which is 0 for a flattened model")
	}
}

// A mirrored model (a left half made from its right, as exporters write symmetric models) has
// its triangles wound clockwise, so Metal's front_facing takes their front for their back.
// OpenGL passes the model's handedness to its fragment shader and turns the facing round with it;
// Metal must do the same, or a mirrored surface is lit from behind and goes dark.
func TestAMirroredModelsFrontIsNotTakenForItsBack(test *testing.T) {
	for _, wanted := range []string{
		"output.handedness = handedness;",
		"bool front = frontFacing != (input.handedness < 0.0);",
	} {
		if !strings.Contains(sceneShaderSource, wanted) {
			test.Errorf("the scene shader lacks %q", wanted)
		}
	}
	if strings.Contains(sceneShaderSource, "if (!frontFacing)") || strings.Contains(sceneShaderSource, "input, frontFacing,") {
		test.Error("the scene shader still shades by front_facing alone")
	}
}

// The scene shader pulls a biased surface along the frame's depthBiasAxis, as OpenGL's biasRay
// does, not straight towards the camera's position.
func TestTheSceneShaderPullsADepthBiasAlongTheFramesAxis(test *testing.T) {
	const pulled = "world.xyz += biasRay(frame.cameraPosition.xyz - world.xyz, frame) * draw.depthBias;"
	if !strings.Contains(sceneShaderSource, pulled) || !strings.Contains(sceneShaderSource, "frame.depthBiasAxis.w") {
		test.Error("the scene shader does not pull a depth bias along frame.depthBiasAxis")
	}
}

// A masked material is cut as OpenGL cuts it: in the scene's fragment shader, under the cutoff,
// what is left made opaque; and in the depth-only passes by a fragment of its own that reckons
// the opacity the same way, so a leaf casts the shadow of its picture.
func TestTheSceneShadersCutAMaskedMaterial(test *testing.T) {
	for _, wanted := range []string{
		"if (color.a < draw.alphaCutoff) discard_fragment();",
		"fragment void maskedDepthFragment(",
		"float opacity = input.surfaceColor.a * draw.baseColor.a;",
		"opacity *= sampleSurface(surfaceTexture, input.surfaceUV, draw.textureSampling).a;",
		"if (opacity < draw.alphaCutoff) discard_fragment();",
	} {
		if !strings.Contains(sceneShaderSource, wanted) {
			test.Errorf("the scene shaders lack %q", wanted)
		}
	}
}

// A single-sided surface's back is cut in the fragment, by the side seen once the model's
// handedness has turned it round (as OpenGL's seenFromBehind), not by the encoder's cull mode:
// the instances of one draw can mirror differently, and a mirrored one's front is wound clockwise.
func TestASingleSidedSurfacesBackIsCutByTheSideSeen(test *testing.T) {
	const cut = "if (draw.singleSided == 1 && !front) discard_fragment();"
	if !strings.Contains(sceneShaderSource, cut) {
		test.Errorf("the scene shader lacks %q", cut)
	}
}
