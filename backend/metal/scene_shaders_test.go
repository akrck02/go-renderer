package metal

import (
	"os"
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

// A picture's colours are stored as the screen shows them. OpenGL and gles keep them so (RGBA8)
// and turn them linear by the power 2.2, which the frame's end undoes, so a picture comes out as
// it went in. Metal must do the same to show the same frame: an sRGB format would use the sRGB
// curve, not the power 2.2, and filter and make the smaller copies in linear light. So no picture
// is stored as sRGB, and every read of a surface or sky picture goes through the power.
func TestPicturesAreTurnedLinearByThePowerOpenGLUses(test *testing.T) {
	header, err := os.ReadFile("scene_darwin.h")
	if err != nil {
		test.Fatal(err)
	}
	if strings.Contains(string(header), "sRGB") {
		test.Error("scene_darwin.h still offers an sRGB texture format")
	}
	for _, wanted := range []string{
		"return float4(pow(texel.rgb, float3(2.2)), texel.a);",
		"color *= pictureColor(sampleSurface(surfaceTexture, input.surfaceUV, draw.textureSampling));",
		"return pow(texel, float3(2.2)); // to linear light",
		"return pow(dayCube.sample(cubeSampler, direction).rgb, float3(2.2));",
		"return pow(nightCube.sample(cubeSampler, celestial).rgb, float3(2.2));",
	} {
		if !strings.Contains(sceneShaderSource, wanted) {
			test.Errorf("the scene shaders lack %q", wanted)
		}
	}
}

// lavaSource is a made-up surface in Metal Shading Language that is not water: it glows with its
// first parameter where its data texture is hot, over its second, the crust.
const lavaSource = `
float4 surfaceShading(float4 color, float3 towardsCamera, SceneVaryings input, bool front,
                      constant FrameUniforms &frame, constant DrawUniforms &draw, constant ShadingUniforms &shading,
                      depth2d<float> shadowMap, depth2d<float> groundDepthMap,
                      texture2d<float> shadingDataFirst, texture2d<float> shadingDataSecond) {
    float heat = shadingDataFirst.sample(shadingDataSampler, (input.worldPosition.xz + 10.0) / 20.0).r;
    return float4(mix(shading.parameters[1].rgb, shading.parameters[0].rgb, heat), 1.0);
}
`

// A shading's library is the scene's two stages around its own surfaceShading: the header, the
// preludes and the main functions, with a displaced that leaves still what does not move, and
// none of the core's water, sky or overlay.
func TestTheLavaShadingsMetalSourceJoinsTheSceneStages(test *testing.T) {
	library := shadingLibrarySource(lavaSource, false)
	for _, part := range []string{sceneShaderHeader, sceneVertexPrelude, sceneFragmentPrelude, stillDisplacement, lavaSource, sceneVertexMain, sceneFragmentMain} {
		if !strings.Contains(library, part) {
			test.Errorf("the lava's library lacks %.60q", part)
		}
	}
	for _, core := range []string{"shadeWater", "skyFragment", "overlayFragment"} {
		if strings.Contains(library, core) {
			test.Errorf("the lava's library holds the core's %s", core)
		}
	}
	if strings.Contains(shadingLibrarySource(lavaSource, true), stillDisplacement) {
		test.Error("a shading that moves its vertices is given the still displaced too")
	}
}
