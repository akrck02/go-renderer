package water

// The water's shadings in GLSL 4.1, for backend/opengl: each joins the scene shader's prelude and
// main (see scene.ShadingSources), and reads the prelude's inputs and its own parameters (see
// shading.go for where each lies). The maths is the one the core's scene shader had for water,
// unchanged, so a sea drawn through this package looks as it did.

// measuresOpenGL names the numbers of the measures parameter, which both stages read.
const measuresOpenGL = `
#define waveLength shadingParameters[1].x
#define colorDepth shadingParameters[1].y
#define shoreFadeDepth shadingParameters[1].z
#define tideMoves (shadingParameters[1].w == 1.0)
`

// tideOpenGL lifts the sea's vertices by its tide, whose grids are the first data texture.
const tideOpenGL = `
#ifdef VERTEX_STAGE
// tideOffset is how far the tide lifts the sea above its level at a point.
float tideOffset(vec2 position) {
    vec4 area = shadingParameters[2];
    vec2 coordinates = (position - area.xy) / (area.zw - area.xy);
    vec2 harmonic = texture(shadingDataFirst, coordinates).rg;
    float angle = shadingParameters[3].x;
    return harmonic.r * cos(angle) + harmonic.g * sin(angle);
}

vec4 displaced(vec4 world) {
    if (tideMoves) world.y += tideOffset(world.xz);
    return world;
}
#endif
`

// wavesOpenGL is the light of waves on water, which the sea and rivers share.
const wavesOpenGL = `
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

// shadeWaves dims the water by the night, mixes in the sky's reflection where the waves are seen
// at a grazing angle, and adds the sun's glint.
vec4 shadeWaves(vec4 color, vec3 towardsCamera) {
    color.rgb *= brightness;
    vec3 normal = waterNormal();
    float fresnel = pow(1.0 - max(dot(normal, towardsCamera), 0.0), 4.0) * 0.85 + 0.03;
    vec3 shaded = mix(color.rgb, mix(horizonColor, skyColor, 0.4), fresnel);
    vec3 reflected = reflect(-normalize(sunDirection), normal);
    shaded += sunColor * pow(max(dot(reflected, towardsCamera), 0.0), 180.0) * 1.6;
    return vec4(shaded, mix(color.a, 1.0, fresnel));
}
`

// seaFragmentOpenGL colours the sea by its depth and fades it into the shore.
const seaFragmentOpenGL = `
// waterDepthHere is the depth of the sea under the fragment (the surface may vary with the tides).
float waterDepthHere() {
    return max(worldPosition.y / verticalScale - groundHeightBelow(worldPosition.xz), 0.0);
}

// waterBodyColor goes from the shallow to the deep color as the water under the fragment deepens.
vec4 waterBodyColor(vec4 deepColor) {
    if (!groundDepthAvailable) return deepColor;
    float waterDepth = waterDepthHere();
    float relativeDepth = waterDepth / max(colorDepth, 1e-6);
    vec4 color = mix(shadingParameters[0], deepColor, 1.0 - exp(-relativeDepth));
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

vec4 surfaceShading(vec4 color, vec3 towardsCamera) {
    vec4 result = shadeWaves(waterBodyColor(color), towardsCamera);
    if (groundDepthAvailable) result = softenShore(result);
    return result;
}
`

// seaOpenGL is the sea: tides, waves, its colour by depth and its shore.
const seaOpenGL = measuresOpenGL + tideOpenGL + "#ifdef FRAGMENT_STAGE\n" + wavesOpenGL + seaFragmentOpenGL + "#endif\n"

// riverOpenGL is a river: waves in its own colour.
const riverOpenGL = measuresOpenGL + "#ifdef FRAGMENT_STAGE\n" + wavesOpenGL + `
vec4 surfaceShading(vec4 color, vec3 towardsCamera) {
    return shadeWaves(color, towardsCamera);
}
#endif
`

// waterfallOpenGL is falling water: streaks that run down at speeds of their own.
const waterfallOpenGL = `
#ifdef FRAGMENT_STAGE
float pseudoRandom(float seed) { return fract(sin(seed * 91.7) * 437.5); }

float waterfallOpacity(float baseOpacity) {
    float lane = floor((worldPosition.x + worldPosition.z) * 40.0);
    float streak = fract(worldPosition.y * 3.0 + time * (0.9 + pseudoRandom(lane) * 0.6) + pseudoRandom(lane));
    return baseOpacity * (0.45 + 0.55 * smoothstep(0.0, 0.5, streak));
}

vec4 surfaceShading(vec4 color, vec3 towardsCamera) {
    color.a = waterfallOpacity(color.a);
    color.rgb *= brightness;
    return color;
}
#endif
`
