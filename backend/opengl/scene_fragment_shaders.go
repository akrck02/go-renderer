package opengl

// The fragment stage of the scene's shaders: see scene_shaders.go for how the parts join.

// sceneFragmentPrelude declares what the fragment stage reads, and the core's lighting functions
// a surface's shading may call.
const sceneFragmentPrelude = `
in vec3 worldPosition;
in vec3 worldNormal;
in float handedness;
in vec4 surfaceColor;
in vec2 surfaceUV;
uniform vec4 baseColor;
uniform float alphaCutoff;         // under it the surface is cut away (scene.Material.AlphaCutoff)
uniform int singleSided;           // 1: the surface's back is not drawn (scene.Material.DoubleSided false)
uniform int textured;              // 1: the material's texture multiplies its colour
uniform sampler2D surfaceTexture;
uniform int fogMakesOpaque;        // 1: thick fog makes the surface opaque (scene.Shading.OpaqueInFog)
uniform vec3 sunDirection;
uniform vec3 sunColor;
uniform vec3 skyColor;
uniform vec3 horizonColor;
uniform vec3 groundColor;
uniform float ambient;
uniform vec3 fogColor;
uniform vec2 fogRange;
uniform vec3 cameraPosition;
uniform float time;
uniform float brightness;          // light level for unlit materials and glows (1 by day, low at night)
uniform sampler2DShadow shadowMap;
uniform mat4 lightViewProjection;
uniform int shadowsEnabled;
uniform float shadowTexelSize;     // in shadow map coordinates
uniform float shadowNormalOffset;  // in world units, pushes the lookup out of the surface
uniform sampler2D groundDepthMap;  // depth of the ground seen from above
uniform mat4 groundDepthViewProjection;
uniform vec2 groundDepthHeightRange; // heights at depth 0 and depth 1 of the ground depth map
uniform bool groundDepthAvailable;
uniform float verticalScale;
uniform int lightCount;            // the point lights this draw takes, up to four (sceneplan.MaxLightsPerDraw)
uniform vec4 lightPositions[4];    // xyz: where, w: the outer radius
uniform vec4 lightColors[4];       // rgb: linear colour times intensity, w: the inner radius
uniform vec4 shadingParameters[8];   // scene.Shading.Parameters
uniform sampler2D shadingDataFirst;  // scene.Shading.DataTextures[0]
uniform sampler2D shadingDataSecond; // scene.Shading.DataTextures[1]
out vec4 fragmentColor;

// shadowRegionFade is 1 inside the shadow region and fades to 0 near its border.
float shadowRegionFade(vec2 coordinates) {
    vec2 distanceToBorder = min(coordinates, 1.0 - coordinates);
    return smoothstep(0.0, 0.08, min(distanceToBorder.x, distanceToBorder.y));
}

// sunVisibility returns how much of the sun reaches the fragment (1 lit, 0 in shadow), filtered 3x3.
float sunVisibility(vec3 normal) {
    if (shadowsEnabled == 0) return 1.0;
    vec4 lightPosition = lightViewProjection * vec4(worldPosition + normal * shadowNormalOffset, 1.0);
    vec3 coordinates = lightPosition.xyz / lightPosition.w * 0.5 + 0.5;
    if (coordinates.z > 1.0 || any(lessThan(coordinates.xy, vec2(0.0))) || any(greaterThan(coordinates.xy, vec2(1.0)))) return 1.0;
    float visible = 0.0;
    for (int offsetX = -1; offsetX <= 1; offsetX++) {
        for (int offsetY = -1; offsetY <= 1; offsetY++) {
            vec2 samplePoint = coordinates.xy + vec2(float(offsetX), float(offsetY)) * shadowTexelSize;
            visible += texture(shadowMap, vec3(samplePoint, coordinates.z - 0.0005));
        }
    }
    return mix(1.0, visible / 9.0, shadowRegionFade(coordinates.xy));
}

// lampLight is the light the draw's point lights bring to a surface: each fades from full at its
// inner radius to nothing at its outer one, as 2D lights do, and lights what faces it.
vec3 lampLight(vec3 surface) {
    vec3 total = vec3(0.0);
    for (int index = 0; index < 4; index++) {
        if (index >= lightCount) break;
        vec3 towardsLight = lightPositions[index].xyz - worldPosition;
        float distance = length(towardsLight);
        float fade = 1.0 - smoothstep(lightColors[index].w, lightPositions[index].w, distance);
        total += lightColors[index].rgb * fade * max(dot(surface, towardsLight / max(distance, 1e-4)), 0.0);
    }
    return total;
}

// seenFromBehind tells whether the fragment's triangle is seen from its back, whose normal is
// turned round: a mirrored model's triangles are wound clockwise, so OpenGL takes its front for
// its back.
bool seenFromBehind() {
    return gl_FrontFacing == (handedness < 0.0);
}

vec3 shadeLit(vec3 color) {
    vec3 normal = normalize(worldNormal);
    if (seenFromBehind()) normal = -normal;
    float sunlight = max(dot(normal, normalize(sunDirection)), 0.0) * sunVisibility(normal);
    vec3 skylight = mix(groundColor, skyColor, normal.y * 0.5 + 0.5) * ambient;
    return color * (skylight + sunColor * sunlight + lampLight(normal));
}

// groundHeightBelow returns the height of the ground below a point (unscaled world units), read
// from the ground depth map: meaningful only where groundDepthAvailable.
float groundHeightBelow(vec2 position) {
    vec4 projected = groundDepthViewProjection * vec4(position.x, 0.0, position.y, 1.0);
    vec2 coordinates = projected.xy / projected.w * 0.5 + 0.5;
    float depth = texture(groundDepthMap, coordinates).r;
    return mix(groundDepthHeightRange.x, groundDepthHeightRange.y, depth);
}

// pictureColor turns a picture's colours, stored as the screen shows them, into linear light by
// the power 2.2 that the frame's end undoes, as gles and the 3DS do, so they come out as they
// went in and match the same colour given as a material.
vec4 pictureColor(vec4 texel) {
    return vec4(pow(texel.rgb, vec3(2.2)), texel.a);
}
`

// defaultSurfaceShading is the core's surfaceShading, by material kind: 0 lit, 1 unlit, 2 glow,
// with the season's foliage and snow on what is lit.
const defaultSurfaceShading = `
uniform int kind;
uniform int foliage;               // 1: the material takes the season's foliage tint
uniform vec4 foliageTint;          // colour and amount (alpha) of the season's foliage
uniform int snowEnabled;
uniform float snowLevel;           // world units, before vertical scaling
uniform float snowBlend;
uniform vec3 snowColor;

// seasonal gives what is lit the season's foliage tint and its snow.
vec4 seasonal(vec4 color) {
    vec3 normal = normalize(worldNormal);
    if (seenFromBehind()) normal = -normal;
    if (foliage == 1 && foliageTint.a > 0.0) {
        float lightness = 0.6 + 0.8 * dot(color.rgb, vec3(0.333));
        color.rgb = mix(color.rgb, foliageTint.rgb * lightness, foliageTint.a);
    }
    if (snowEnabled == 1) {
        float height = worldPosition.y / max(verticalScale, 1e-6);
        float covered = smoothstep(snowLevel - snowBlend, snowLevel + snowBlend, height) * smoothstep(0.45, 0.8, normal.y);
        color.rgb = mix(color.rgb, snowColor, covered);
    }
    return color;
}

vec4 surfaceShading(vec4 color, vec3 towardsCamera) {
    if (kind == 0 || kind == 2) color = seasonal(color);
    if (kind == 0) {
        color.rgb = shadeLit(color.rgb);
    } else if (kind == 2) {
        // glows: lit by day, its own colour in the dark
        color.rgb = max(shadeLit(color.rgb), color.rgb * (1.0 - brightness) * 1.4);
    } else {
        color.rgb *= brightness;
    }
    return color;
}
`

// sceneFragmentMain cuts what the material cuts away, gathers its colour, shades it with
// surfaceShading, and lays the fog and the gamma over it.
const sceneFragmentMain = `
void main() {
    if (singleSided == 1 && seenFromBehind()) discard; // glTF's back-face culling, mirrored models included
    vec4 color = surfaceColor * baseColor;
    if (textured == 1) color *= pictureColor(texture(surfaceTexture, surfaceUV));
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
    fragmentColor = vec4(pow(max(color.rgb, vec3(0.0)), vec3(1.0 / 2.2)), color.a);
}
`

// sceneFragmentShader is the core's fragment shader.
const sceneFragmentShader = sceneShaderVersion + fragmentStage + sceneFragmentPrelude + defaultSurfaceShading + sceneFragmentMain + "\x00"

// shadingFragmentSource is the fragment shader of a program for a shading's source.
func shadingFragmentSource(source string) string {
	return sceneShaderVersion + fragmentStage + sceneFragmentPrelude + source + sceneFragmentMain
}
