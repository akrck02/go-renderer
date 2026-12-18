package gles

// The scene's shaders are built from three parts, as backend/opengl's are: a prelude of
// documented inputs, a surface's own function, and main. The core's program joins the prelude and
// main with the core's surfaceShading (defaultSurfaceShading); a material whose scene.Shading has
// an OpenGLES source is drawn by a program that joins them with that source instead
// (shadingVertexSource, shadingFragmentSource). Fog and the screen's gamma are main's.
//
// A source is GLSL ES 1.00 (#version 100: OpenGL ES 2, WebGL), given to the fragment stage with
// FRAGMENT_STAGE defined and, when the shading MovesVertices, to the vertex stage too, with
// VERTEX_STAGE defined, each function behind its #ifdef:
//
//	vec4 displaced(vec4 world)                           // vertex stage, with MovesVertices
//	vec4 surfaceShading(vec4 color, vec3 towardsCamera)  // fragment stage, always
//
// The inputs are backend/opengl's, by the same names: time (SceneRenderer.Seconds),
// cameraPosition, verticalScale, shadingParameters[8], shadingDataFirst and shadingDataSecond in
// both stages; worldPosition, worldNormal, surfaceColor, surfaceUV, sunDirection, sunColor,
// skyColor, horizonColor, groundColor, ambient, brightness, groundDepthAvailable,
// groundHeightBelow, shadeLit, sunVisibility, lampLight and seenFromBehind in the fragment stage.
// This renderer draws no shadows and no ground depth map: sunVisibility is always 1, and
// groundDepthAvailable is false. A data texture reads zeros on a device without half-float
// textures (Limits.ReadsHalfFloatTextures), and in the vertex stage of a GPU that reads no
// textures there, where the shading does not compile and is drawn by the core.

// The defines that tell a shading's source which stage it is compiled in, after the version line
// GLSL ES wants first.
const (
	vertexStage   = "#version 100\n#define VERTEX_STAGE\n"
	fragmentStage = "#version 100\n#define FRAGMENT_STAGE\n"
)

// sceneVertexPrelude declares what the vertex stage reads. The normal matrix (the inverse
// transpose of the model's rotation and scale, which keeps normals perpendicular under scales
// that differ per axis) comes worked out, as GLSL ES 1.00 has no inverse. A uniform of both
// stages must have one precision, which a GPU without highp fragments cannot give it, so the
// vertex stage's own copies of the shared inputs have names of their own, which the defines
// give their documented names.
const sceneVertexPrelude = `
attribute vec3 vertexPosition;
attribute vec3 vertexNormal;
attribute vec4 vertexColor;
attribute vec2 vertexUV;
uniform mat4 viewProjection;
uniform mat4 model;
uniform mat3 normalMatrix;
uniform float modelHandedness; // -1 for a mirrored model: sceneplan.Handedness
uniform vec4 tint;
uniform float vertexVerticalScale;  // the fragment stage's verticalScale
uniform vec4 texturePlacement; // scale along u and v, then offset along u and v
uniform float depthBias;        // share of the distance the surface is pulled towards the camera
uniform vec3 viewerPosition;    // the fragment stage's cameraPosition
uniform vec4 depthBiasAxis;     // the way the camera looks, and 1 for an orthographic one (sceneplan.DepthBiasAxis)
uniform float vertexTime;                  // the fragment stage's time
uniform vec4 vertexShadingParameters[8];   // the fragment stage's shadingParameters
uniform sampler2D shadingDataFirst;        // scene.Shading.DataTextures[0]
uniform sampler2D shadingDataSecond;       // scene.Shading.DataTextures[1]
#define cameraPosition viewerPosition
#define verticalScale vertexVerticalScale
#define time vertexTime
#define shadingParameters vertexShadingParameters
varying vec3 worldPosition;
varying vec3 worldNormal;
varying float handedness; // -1 for a mirrored model (sceneplan.Handedness), whose front faces are wound clockwise
varying vec4 surfaceColor;
varying vec2 surfaceUV;

// biasRay is the line a depth bias pulls a surface along, given the way to the eye: that way for
// a perspective camera, which sees along it; its share along the camera's axis for an
// orthographic one, which sees along parallel lines (sceneplan.DepthBiasAxis).
vec3 biasRay(vec3 towardsEye) {
    return mix(towardsEye, depthBiasAxis.xyz * dot(towardsEye, depthBiasAxis.xyz), depthBiasAxis.w);
}
`

// stillDisplacement is the displaced of the core, and of a shading that does not move its
// vertices: every vertex stays where it is.
const stillDisplacement = `
vec4 displaced(vec4 world) { return world; }
`

// sceneVertexMain places a mesh in the world, moved by its surface, raised by the vertical
// exaggeration, and passes on its world position, normal and colour (the vertex colour times the
// instance's tint).
const sceneVertexMain = `
void main() {
    vec4 world = displaced(model * vec4(vertexPosition, 1.0));
    world.y *= verticalScale;
    worldPosition = world.xyz;
    vec3 normal = normalMatrix * vertexNormal;
    normal.y /= verticalScale;
    worldNormal = normal;
    handedness = modelHandedness;
    surfaceColor = vertexColor * tint;
    surfaceUV = vertexUV * texturePlacement.xy + texturePlacement.zw;
    // thin surfaces on the terrain (rivers) are drawn a little closer, so its simpler far versions do not hide them
    if (depthBias > 0.0) world.xyz += biasRay(viewerPosition - world.xyz) * depthBias;
    gl_Position = viewProjection * world;
}
`

// sceneVertexShader is the core's vertex shader.
const sceneVertexShader = vertexStage + sceneVertexPrelude + stillDisplacement + sceneVertexMain

// sceneFragmentPrelude declares what the fragment stage reads, and the lighting functions a
// surface's shading may call. Colours are linear and turned to the screen's gamma at the end,
// like the desktop renderer: outputExponent is 1/2.2 for that, or 1 to leave them linear for a
// target that encodes sRGB itself (a uniform rather than a second program, as it changes nothing
// else and a power of 1 costs next to nothing).
const sceneFragmentPrelude = `
// High precision is optional for fragment shaders: a GPU without it (the Mali-400) refuses a
// shader that asks for it unguarded. The world's positions want it where the GPU has it.
#ifdef GL_FRAGMENT_PRECISION_HIGH
precision highp float;
#else
precision mediump float;
#endif
varying vec3 worldPosition;
varying vec3 worldNormal;
varying float handedness;
varying vec4 surfaceColor;
varying vec2 surfaceUV;
uniform vec4 baseColor;
uniform float alphaCutoff;         // under it the surface is cut away (scene.Material.AlphaCutoff)
uniform int singleSided;           // 1: the surface's back is not drawn (scene.Material.DoubleSided false)
uniform int textured;              // 1: the material's texture multiplies its colour
uniform sampler2D surfaceTexture;
uniform int fogMakesOpaque;        // 1: thick fog makes the surface opaque (scene.Shading.OpaqueInFog)
uniform vec3 cameraPosition;
uniform vec3 sunDirection;
uniform vec3 sunColor;
uniform vec3 skyColor;
uniform vec3 horizonColor;
uniform vec3 groundColor;
uniform float ambient;
uniform float brightness;
uniform float time;
uniform float verticalScale;
uniform vec3 fogColor;
uniform vec2 fogRange;
uniform float outputExponent;
uniform int lightCount;            // the point lights this draw takes, up to four
uniform vec4 lightPositions[4];    // xyz: where, w: the outer radius
uniform vec4 lightColors[4];       // rgb: linear colour times intensity, w: the inner radius
uniform vec4 shadingParameters[8];   // scene.Shading.Parameters
uniform sampler2D shadingDataFirst;  // scene.Shading.DataTextures[0]
uniform sampler2D shadingDataSecond; // scene.Shading.DataTextures[1]

// groundDepthAvailable is false: this renderer draws no ground depth map.
const bool groundDepthAvailable = false;

// groundHeightBelow would be the ground's height below a point; with no ground depth map, it is 0.
float groundHeightBelow(vec2 position) { return 0.0; }

// sunVisibility is how much of the sun reaches the fragment: all of it, with no shadows here.
float sunVisibility(vec3 normal) { return 1.0; }

// lampLight is what the draw's point lights bring, as opengl's sceneFragmentPrelude's.
vec3 lampLight(vec3 normal) {
    vec3 total = vec3(0.0);
    for (int index = 0; index < 4; index++) {
        if (index >= lightCount) break;
        vec3 towardsLight = lightPositions[index].xyz - worldPosition;
        float distance = length(towardsLight);
        float fade = 1.0 - smoothstep(lightColors[index].w, lightPositions[index].w, distance);
        total += lightColors[index].rgb * fade * max(dot(normal, towardsLight / max(distance, 1e-4)), 0.0);
    }
    return total;
}

// seenFromBehind tells whether the fragment's triangle is seen from its back, as opengl's does: a
// mirrored model's front faces are wound clockwise.
bool seenFromBehind() {
    return gl_FrontFacing == (handedness < 0.0);
}

vec3 shadeLit(vec3 color) {
    vec3 normal = normalize(worldNormal);
    if (seenFromBehind()) normal = -normal;
    float sunlight = max(dot(normal, normalize(sunDirection)), 0.0);
    vec3 skylight = mix(groundColor, skyColor, normal.y * 0.5 + 0.5) * ambient;
    return color * (skylight + sunColor * sunlight + lampLight(normal));
}

// textureColor reads the surface's texture as linear light: a picture's colours are sRGB, as a
// PNG's are, and OpenGL ES 2 has no texture format that turns them by itself.
vec4 textureColor(vec2 uv) {
    vec4 texel = texture2D(surfaceTexture, uv);
    return vec4(pow(texel.rgb, vec3(2.2)), texel.a);
}
`

// defaultSurfaceShading is the core's surfaceShading, by kind: 0 lit, 1 unlit, 2 glow (the
// values of scene.MaterialKind), with the season's foliage tint and snow on what is lit, as
// opengl's.
const defaultSurfaceShading = `
uniform int kind;
uniform int foliage;               // 1: the material takes the season's foliage tint
uniform vec4 foliageTint;          // colour and amount (alpha) of the season's foliage
uniform int snowEnabled;
uniform float snowLevel;           // world units, before vertical scaling
uniform float snowBlend;
uniform vec3 snowColor;

// snowy covers what faces up above the snow's level, blending over its band.
vec4 snowy(vec4 color) {
    vec3 normal = normalize(worldNormal);
    if (seenFromBehind()) normal = -normal;
    float height = worldPosition.y / max(verticalScale, 1e-6);
    float covered = smoothstep(snowLevel - snowBlend, snowLevel + snowBlend, height) * smoothstep(0.45, 0.8, normal.y);
    color.rgb = mix(color.rgb, snowColor, covered);
    return color;
}

// tinted gives foliage the season's colour, keeping its light and dark.
vec4 tinted(vec4 color) {
    float lightness = 0.6 + 0.8 * dot(color.rgb, vec3(0.333));
    color.rgb = mix(color.rgb, foliageTint.rgb * lightness, foliageTint.a);
    return color;
}

vec4 surfaceShading(vec4 color, vec3 towardsCamera) {
    bool lit = kind == 0 || kind == 2;
    if (lit && foliage == 1 && foliageTint.a > 0.0) color = tinted(color);
    if (lit && snowEnabled == 1) color = snowy(color);
    if (kind == 0) {
        color.rgb = shadeLit(color.rgb);
    } else if (kind == 2) {
        color.rgb = max(shadeLit(color.rgb), color.rgb * (1.0 - brightness) * 1.4);
    } else {
        color.rgb *= brightness;
    }
    return color;
}
`

// sceneFragmentMain cuts what the material cuts away, gathers its colour, shades it with
// surfaceShading, and lays the fog and the screen's gamma over it.
const sceneFragmentMain = `
void main() {
    if (singleSided == 1 && seenFromBehind()) discard; // glTF's back-face culling, mirrored models included
    vec4 color = surfaceColor * baseColor;
    if (textured == 1) color *= textureColor(surfaceUV);
    if (alphaCutoff > 0.0) {
        if (color.a < alphaCutoff) discard; // a leaf or fence card: only its picture is drawn
        color.a = 1.0;                      // and what is drawn of it is opaque
    }
    color = surfaceShading(color, normalize(cameraPosition - worldPosition));
    if (fogRange.y > fogRange.x) {
        float fogAmount = smoothstep(fogRange.x, fogRange.y, distance(cameraPosition, worldPosition));
        color.rgb = mix(color.rgb, fogColor, fogAmount);
        color.a = mix(color.a, 1.0, fogAmount * float(fogMakesOpaque));
    }
    gl_FragColor = vec4(pow(max(color.rgb, vec3(0.0)), vec3(outputExponent)), color.a);
}
`

// sceneFragmentShader is the core's fragment shader.
const sceneFragmentShader = fragmentStage + sceneFragmentPrelude + defaultSurfaceShading + sceneFragmentMain

// shadingVertexSource is the vertex shader of a program for a shading's source: the source's own
// displaced when it moves its vertices, or one that leaves them where they are.
func shadingVertexSource(source string, movesVertices bool) string {
	if movesVertices {
		return vertexStage + sceneVertexPrelude + source + sceneVertexMain
	}
	return sceneVertexShader
}

// shadingFragmentSource is the fragment shader of a program for a shading's source.
func shadingFragmentSource(source string) string {
	return fragmentStage + sceneFragmentPrelude + source + sceneFragmentMain
}
