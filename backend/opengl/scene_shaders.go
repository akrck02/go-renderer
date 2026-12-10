package opengl

// sceneVertexShader transforms meshes and GPU instances. Attributes: 0 position, 1 normal,
// 2 color, 3-6 instance matrix columns, 7 instance color, 8 UV (from its own buffer). The vertical scale exaggerates
// heights (and corrects normals) without touching the geometry. Meshes with sway (plants modelled
// with height 1 and the base at the origin) bend with the wind, more at the top.
const sceneVertexShader = `
#version 410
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
uniform int kind;                    // material kind; 2 = water
uniform int levelVariationEnabled;
uniform sampler2D levelVariation;    // r: in phase, g: in quadrature (world units)
uniform vec4 levelVariationArea;     // minimum x, minimum z, maximum x, maximum z
uniform float levelVariationAngle;
uniform float depthBias;             // share of the distance the surface is pulled towards the camera
uniform vec4 depthBiasAxis;          // the way the camera looks, and 1 for an orthographic one (sceneplan.DepthBiasAxis)
uniform vec3 cameraPosition;
uniform vec4 texturePlacement;       // scale along u and v, then offset along u and v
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

// levelOffset is how far a varying water surface (tides) is above its level at a point.
float levelOffset(vec2 position) {
    vec2 coordinates = (position - levelVariationArea.xy) / (levelVariationArea.zw - levelVariationArea.xy);
    vec2 harmonic = texture(levelVariation, coordinates).rg;
    return harmonic.r * cos(levelVariationAngle) + harmonic.g * sin(levelVariationAngle);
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
    if (kind == 2 && levelVariationEnabled == 1) world.y += levelOffset(world.xz);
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
` + "\x00"

// sceneFragmentShader shades by material kind: 0 lit, 1 unlit, 2 water, 3 waterfall, 4 glow.
const sceneFragmentShader = `
#version 410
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
uniform int kind;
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
uniform float waveLength;
uniform float brightness;          // light level for water and unlit materials (1 by day, low at night)
uniform sampler2DShadow shadowMap;
uniform mat4 lightViewProjection;
uniform int shadowsEnabled;
uniform float shadowTexelSize;     // in shadow map coordinates
uniform float shadowNormalOffset;  // in world units, pushes the lookup out of the surface
uniform sampler2D seabedMap;       // depth of the ground seen from above
uniform mat4 seabedViewProjection;
uniform vec2 seabedHeightRange;    // heights at depth 0 and depth 1 of the seabed map
uniform int seabedEnabled;
uniform float verticalScale;
uniform vec4 waterShallowColor;
uniform float waterColorDepth;
uniform float shoreFadeDepth;      // the sea fades out over this depth at the shore, with a line of foam
uniform int seaSurface;            // 1 for the environment's sea; rivers and lakes keep their own colour
uniform int foliage;               // 1: the material takes the season's foliage tint
uniform vec4 foliageTint;          // colour and amount (alpha) of the season's foliage
uniform int snowEnabled;
uniform float snowLevel;           // world units, before vertical scaling
uniform float snowBlend;
uniform vec3 snowColor;
uniform int lightCount;            // the point lights this draw takes, up to four (sceneplan.MaxLightsPerDraw)
uniform vec4 lightPositions[4];    // xyz: where, w: the outer radius
uniform vec4 lightColors[4];       // rgb: linear colour times intensity, w: the inner radius
out vec4 fragmentColor;

float pseudoRandom(float seed) { return fract(sin(seed * 91.7) * 437.5); }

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

vec3 waterNormal() {
    vec2 position = worldPosition.xz;
    vec2 slope = vec2(0.0);
    vec2 directions[4] = vec2[4](normalize(vec2(1.0, 0.4)), normalize(vec2(-0.6, 1.0)), normalize(vec2(0.3, -1.0)), normalize(vec2(-1.0, -0.2)));
    float frequencies[4] = float[4](1.0, 1.9, 3.4, 5.9);
    float waveNumber = 6.2831853 / max(waveLength, 1e-6);
    for (int wave = 0; wave < 4; wave++) {
        float frequency = waveNumber * frequencies[wave];
        slope += directions[wave] * cos(dot(position, directions[wave]) * frequency + time * (1.2 + float(wave) * 0.5)) * (0.5 / frequencies[wave]);
    }
    // waves fade with distance so that far water does not alias into regular stripes
    float fade = 1.0 / (1.0 + distance(cameraPosition, worldPosition) / (waveLength * 60.0));
    return normalize(vec3(-slope.x * 0.12 * fade, 1.0, -slope.y * 0.12 * fade));
}

// seabedHeight returns the height of the ground under the fragment (unscaled world units).
float seabedHeight() {
    vec4 projected = seabedViewProjection * vec4(worldPosition.x, 0.0, worldPosition.z, 1.0);
    vec2 coordinates = projected.xy / projected.w * 0.5 + 0.5;
    float depth = texture(seabedMap, coordinates).r;
    return mix(seabedHeightRange.x, seabedHeightRange.y, depth);
}

// waterBodyColor goes from the shallow to the deep color as the water under the fragment deepens.
// waterDepthHere is the depth of the sea under the fragment (the surface may vary with the tides).
float waterDepthHere() {
    return max(worldPosition.y / verticalScale - seabedHeight(), 0.0);
}

vec4 waterBodyColor(vec4 deepColor) {
    if (seabedEnabled == 0 || seaSurface == 0) return deepColor;
    float waterDepth = waterDepthHere();
    float relativeDepth = waterDepth / max(waterColorDepth, 1e-6);
    vec4 color = mix(waterShallowColor, deepColor, 1.0 - exp(-relativeDepth));
    // deep water hides the seabed completely, including where the geometry ends
    color.a = mix(color.a, 1.0, smoothstep(3.0, 6.0, relativeDepth));
    return color;
}

// softenShore fades the sea into the beach instead of cutting it where it meets the ground, with a
// thin moving line of foam just before the water ends.
vec4 softenShore(vec4 color) {
    float depth = waterDepthHere();
    float fade = max(shoreFadeDepth, 1e-6);
    float surf = 0.5 + 0.5 * sin(time * 1.4 + (worldPosition.x + worldPosition.z) * 3.0 / fade * 0.01);
    float foam = (1.0 - smoothstep(fade * 0.3, fade * 1.3, depth)) * smoothstep(0.0, fade * 0.3, depth) * (0.55 + 0.45 * surf);
    color.rgb = mix(color.rgb, vec3(0.95) * brightness, foam * 0.6);
    color.a *= smoothstep(0.0, fade, depth);
    return color;
}

vec4 shadeWater(vec4 color, vec3 towardsCamera) {
    color = waterBodyColor(color);
    color.rgb *= brightness;
    vec3 normal = waterNormal();
    float fresnel = pow(1.0 - max(dot(normal, towardsCamera), 0.0), 4.0) * 0.85 + 0.03;
    vec3 shaded = mix(color.rgb, mix(horizonColor, skyColor, 0.4), fresnel);
    vec3 reflected = reflect(-normalize(sunDirection), normal);
    shaded += sunColor * pow(max(dot(reflected, towardsCamera), 0.0), 180.0) * 1.6;
    vec4 result = vec4(shaded, mix(color.a, 1.0, fresnel));
    if (seaSurface == 1 && seabedEnabled == 1) result = softenShore(result);
    return result;
}


float waterfallOpacity(float baseOpacity) {
    float lane = floor((worldPosition.x + worldPosition.z) * 40.0);
    float streak = fract(worldPosition.y * 3.0 + time * (0.9 + pseudoRandom(lane) * 0.6) + pseudoRandom(lane));
    return baseOpacity * (0.45 + 0.55 * smoothstep(0.0, 0.5, streak));
}

// pictureColor turns a picture's colours, stored as the screen shows them, into linear light by
// the power 2.2 that the frame's end undoes, as gles and the 3DS do, so they come out as they
// went in and match the same colour given as a material.
vec4 pictureColor(vec4 texel) {
    return vec4(pow(texel.rgb, vec3(2.2)), texel.a);
}

void main() {
    if (singleSided == 1 && seenFromBehind()) discard; // glTF's back-face culling, mirrored models included
    vec4 color = surfaceColor * baseColor;
    if (textured == 1) color *= pictureColor(texture(surfaceTexture, surfaceUV));
    if (alphaCutoff > 0.0) {
        if (color.a < alphaCutoff) discard; // a leaf or fence card: only its picture is drawn
        color.a = 1.0;                      // and what is drawn of it is opaque
    }
    vec3 towardsCamera = normalize(cameraPosition - worldPosition);
    if (kind == 0 || kind == 4) {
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
    }
    if (kind == 0) {
        color.rgb = shadeLit(color.rgb);
    } else if (kind == 4) {
        // glows: lit by day, its own colour in the dark
        color.rgb = max(shadeLit(color.rgb), color.rgb * (1.0 - brightness) * 1.4);
    } else if (kind == 2) {
        color = shadeWater(color, towardsCamera);
    } else if (kind == 3) {
        color.a = waterfallOpacity(color.a);
        color.rgb *= brightness;
    } else {
        color.rgb *= brightness;
    }
    if (fogRange.y > fogRange.x) {
        float fogAmount = smoothstep(fogRange.x, fogRange.y, distance(cameraPosition, worldPosition));
        color.rgb = mix(color.rgb, fogColor, fogAmount);
        color.a = mix(color.a, 1.0, fogAmount * step(1.5, float(kind)));
    }
    fragmentColor = vec4(pow(max(color.rgb, vec3(0.0)), vec3(1.0 / 2.2)), color.a);
}
` + "\x00"

// depthOnlyFragmentShader writes only depth; it pairs with sceneVertexShader for the shadow and
// seabed passes.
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
