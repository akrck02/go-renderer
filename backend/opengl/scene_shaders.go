package opengl

// The scene's shaders are each built from three parts: a prelude of documented inputs, a surface's
// own function, and main. The core's program joins the prelude and main with the core's
// functions (defaultDisplacement, defaultSurfaceShading); a material whose scene.Shading has an
// OpenGL source is drawn by a program that joins them with that source instead (shadingVertexSource,
// shadingFragmentSource). Fog and gamma are main's, so every surface gets them alike.
//
// A source is GLSL 4.1, given to both stages: the vertex stage defines VERTEX_STAGE and the
// fragment stage FRAGMENT_STAGE, so one source can hold both functions, each behind its #ifdef:
//
//	vec4 displaced(vec4 world)                           // vertex stage, with MovesVertices
//	vec4 surfaceShading(vec4 color, vec3 towardsCamera)  // fragment stage, always
//
// displaced is given the vertex in the world, already bent by the wind and before the vertical
// scale, and returns where it is drawn. surfaceShading is given the material's colour (its base
// colour, the vertex colour and its picture, in linear light, after the alpha cutoff) and the
// unit vector towards the camera, and returns the colour in linear light, with its opacity.
//
// What both stages read (sceneVertexPrelude, sceneFragmentPrelude):
//
//	float time                          seconds, as given to Draw
//	vec3 cameraPosition                 in the world
//	float verticalScale                 scene.Environment.VerticalScale
//	vec4 shadingParameters[8]           scene.Shading.Parameters, in order
//	sampler2D shadingDataFirst          scene.Shading.DataTextures[0], linearly filtered; zeros when nil
//	sampler2D shadingDataSecond         scene.Shading.DataTextures[1], linearly filtered; zeros when nil
//
// What the fragment stage reads, besides:
//
//	vec3 worldPosition, worldNormal     the fragment in the world (the normal not normalized)
//	vec4 surfaceColor; vec2 surfaceUV   the vertex colour and the picture's coordinates
//	vec3 sunDirection, sunColor         towards the sun (or the moon), and its light
//	vec3 skyColor, horizonColor, groundColor   the sky's light from above, at the horizon, from below
//	float ambient                       how much of the sky's light reaches a surface
//	float brightness                    the night's brightness: 1 by day, low at night
//	bool groundDepthAvailable           the ground depth map was drawn (scene.Shading.ReadsGroundDepth)
//	float groundHeightBelow(vec2 xz)    the ground's height below a point, before the vertical scale
//	vec3 shadeLit(vec3 color)           the colour lit as the core lights it: sun, shadow, sky, lamps
//	float sunVisibility(vec3 normal)    1 in the sun, 0 in shadow
//	vec3 lampLight(vec3 normal)         the point lights' light on a surface
//	bool seenFromBehind()               the fragment's triangle is seen from its back

// sceneShaderVersion opens every scene shader: GLSL's version must be its first line.
const sceneShaderVersion = "#version 410\n"

// The defines that tell a shading's source which stage it is compiled in.
const (
	vertexStage   = "#define VERTEX_STAGE\n"
	fragmentStage = "#define FRAGMENT_STAGE\n"
)

// sceneVertexPrelude declares what the vertex stage reads and the functions main uses. Attributes:
// 0 position, 1 normal, 2 color, 3-6 instance matrix columns, 7 instance color, 8 UV (from its own
// buffer). The vertical scale exaggerates heights (and corrects normals) without touching the
// geometry. Meshes with sway (plants modelled with height 1 and the base at the origin) bend with
// the wind, more at the top.
const sceneVertexPrelude = `
layout(location = 0) in vec3 vertexPosition;
layout(location = 1) in vec3 vertexNormal;
layout(location = 2) in vec4 vertexColor;
layout(location = 3) in vec4 instanceColumnOne;
layout(location = 4) in vec4 instanceColumnTwo;
layout(location = 5) in vec4 instanceColumnThree;
layout(location = 6) in vec4 instanceColumnFour;
layout(location = 7) in vec4 instanceColor;
layout(location = 8) in vec2 vertexUV;
uniform mat4 projection;
uniform mat4 view;
uniform mat4 model;
uniform mat3 normalMatrix;    // turns the model's normals: sceneplan.NormalMatrix, worked out on the processor
uniform float modelHandedness; // -1 for a mirrored model: sceneplan.Handedness
uniform int instanced;
uniform float verticalScale;
uniform float time;
uniform float sway;           // how much the wind bends this mesh
uniform vec2 windDirection;   // horizontal (x, z)
uniform float windStrength;
uniform float depthBias;             // share of the distance the surface is pulled towards the camera
uniform vec4 depthBiasAxis;          // the way the camera looks, and 1 for an orthographic one (sceneplan.DepthBiasAxis)
uniform vec3 cameraPosition;
uniform vec4 texturePlacement;       // scale along u and v, then offset along u and v
uniform vec4 shadingParameters[8];   // scene.Shading.Parameters
uniform sampler2D shadingDataFirst;  // scene.Shading.DataTextures[0]
uniform sampler2D shadingDataSecond; // scene.Shading.DataTextures[1]
out vec3 worldPosition;
out vec3 worldNormal;
out float handedness;         // -1 for a mirrored model and instance (sceneplan.Handedness), whose front faces are wound clockwise
out vec4 surfaceColor;
out vec2 surfaceUV;
// windBend moves a vertex along the wind, growing with the square of its height in the model, with
// gusts whose phase depends on where the model stands.
vec2 windBend(mat4 modelMatrix) {
    if (sway == 0.0 || windStrength == 0.0) return vec2(0.0);
    vec3 base = modelMatrix[3].xyz;
    float modelHeight = length(modelMatrix[1].xyz);
    float phase = base.x * 37.0 + base.z * 23.0;
    float gust = 0.65 + 0.35 * sin(time * (1.3 + windStrength) + phase) + 0.15 * sin(time * 3.7 + phase * 1.7);
    float height = max(vertexPosition.y, 0.0);
    return windDirection * (sway * windStrength * gust * height * height * modelHeight);
}

// handednessOf is -1 for a matrix that mirrors, 1 for one that does not, read as
// sceneplan.Handedness reads it: by its determinant's sign, or, flattened along an axis (a
// determinant of 0), by how the two other axes turn about the flattened one, that axis's own
// cofactor.
float handednessOf(mat3 matrix, mat3 turned) {
    float determinant = dot(matrix[0], turned[0]);
    if (determinant != 0.0) return determinant < 0.0 ? -1.0 : 1.0;
    int flattened = 0;
    for (int column = 1; column < 3; column++) {
        if (dot(turned[column], turned[column]) > dot(turned[flattened], turned[flattened])) flattened = column;
    }
    return turned[flattened][flattened] < 0.0 ? -1.0 : 1.0;
}

// cofactors turns normals as the inverse transpose does, up to a positive scale that the fragment
// shader's normalize takes away, without dividing: an instance flattened along one axis (a scale of
// 0) still has normals, where the inverse would give NaN. A mirrored instance keeps its normals'
// side, as its handedness says, which it also gives (mirror).
mat3 cofactors(mat3 matrix, out float mirror) {
    mat3 turned = mat3(cross(matrix[1], matrix[2]), cross(matrix[2], matrix[0]), cross(matrix[0], matrix[1]));
    mirror = handednessOf(matrix, turned);
    return turned * mirror;
}

// biasRay is the line a depth bias pulls a surface along, given the way to the eye: that way for
// a perspective camera, which sees along it; its share along the camera's axis for an
// orthographic one, which sees along parallel lines (sceneplan.DepthBiasAxis).
vec3 biasRay(vec3 towardsEye) {
    return mix(towardsEye, depthBiasAxis.xyz * dot(towardsEye, depthBiasAxis.xyz), depthBiasAxis.w);
}
`

// defaultDisplacement is the core's displaced: today's sea rises and falls with its tides
// (the level variation); every other surface stays where it is.
// TODO(akrck02): the tides move to the water package's shading (proposal 7, T14).
const defaultDisplacement = `
uniform int kind;                    // material kind; 2 = water
uniform int levelVariationEnabled;
uniform sampler2D levelVariation;    // r: in phase, g: in quadrature (world units)
uniform vec4 levelVariationArea;     // minimum x, minimum z, maximum x, maximum z
uniform float levelVariationAngle;

// levelOffset is how far a varying water surface (tides) is above its level at a point.
float levelOffset(vec2 position) {
    vec2 coordinates = (position - levelVariationArea.xy) / (levelVariationArea.zw - levelVariationArea.xy);
    vec2 harmonic = texture(levelVariation, coordinates).rg;
    return harmonic.r * cos(levelVariationAngle) + harmonic.g * sin(levelVariationAngle);
}

vec4 displaced(vec4 world) {
    if (kind == 2 && levelVariationEnabled == 1) world.y += levelOffset(world.xz);
    return world;
}
`

// stillDisplacement is displaced for a shading that does not move its vertices.
const stillDisplacement = `
vec4 displaced(vec4 world) { return world; }
`

// sceneVertexMain places each vertex: the model and its instance, the wind, the surface's own
// displacement, the vertical scale and the depth bias.
const sceneVertexMain = `
void main() {
    mat4 modelMatrix = model;
    vec4 color = vertexColor;
    // the inverse transpose keeps normals perpendicular under scales that differ per axis
    vec3 normal = normalMatrix * vertexNormal;
    float instanceHandedness = 1.0;
    if (instanced == 1) {
        mat4 instance = mat4(instanceColumnOne, instanceColumnTwo, instanceColumnThree, instanceColumnFour);
        modelMatrix = model * instance;
        normal = normalMatrix * (cofactors(mat3(instance), instanceHandedness) * vertexNormal);
        color *= instanceColor;
    }
    vec4 world = modelMatrix * vec4(vertexPosition, 1.0);
    world.xz += windBend(modelMatrix);
    world = displaced(world);
    world.y *= verticalScale;
    normal.y /= verticalScale;
    worldPosition = world.xyz;
    worldNormal = normal;
    handedness = modelHandedness * instanceHandedness;
    surfaceColor = color;
    surfaceUV = vertexUV * texturePlacement.xy + texturePlacement.zw;
    // thin surfaces on the terrain (rivers) are drawn a little closer, so its simpler far versions do not hide them
    if (depthBias > 0.0) world.xyz += biasRay(cameraPosition - world.xyz) * depthBias;
    gl_Position = projection * view * world;
}
`

// sceneVertexShader is the core's vertex shader, which the shadow and ground depth passes use too.
const sceneVertexShader = sceneShaderVersion + vertexStage + sceneVertexPrelude + defaultDisplacement + sceneVertexMain + "\x00"

// shadingVertexSource is the vertex shader of a program for a shading's source: the source's own
// displaced when it moves its vertices, or one that leaves them where they are.
func shadingVertexSource(source string, movesVertices bool) string {
	if movesVertices {
		return sceneShaderVersion + vertexStage + sceneVertexPrelude + source + sceneVertexMain
	}
	return sceneShaderVersion + vertexStage + sceneVertexPrelude + stillDisplacement + sceneVertexMain
}

// depthOnlyFragmentShader writes only depth; it pairs with sceneVertexShader for the shadow and
// ground depth passes.
const depthOnlyFragmentShader = `
#version 410
void main() {
}
` + "\x00"

// maskedDepthFragmentShader writes only depth, and none where a masked material is cut (see
// scene.Material.AlphaCutoff): its opacity is reckoned as sceneFragmentShader reckons it.
const maskedDepthFragmentShader = `
#version 410
in vec4 surfaceColor;
in vec2 surfaceUV;
uniform vec4 baseColor;
uniform float alphaCutoff;
uniform int textured;
uniform sampler2D surfaceTexture;
void main() {
    float opacity = surfaceColor.a * baseColor.a;
    if (textured == 1) opacity *= texture(surfaceTexture, surfaceUV).a;
    if (opacity < alphaCutoff) discard;
}
` + "\x00"
